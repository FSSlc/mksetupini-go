package pkgset

import (
	"bufio"
	"crypto/sha512"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/liuchang/mksetupini-go/internal/hint"
	"github.com/liuchang/mksetupini-go/internal/logx"
	"github.com/liuchang/mksetupini-go/internal/pastmistakes"
	"github.com/liuchang/mksetupini-go/internal/pystr"
	"github.com/liuchang/mksetupini-go/internal/tarcheck"
)

// PackageCompressions supported for package archives.
var PackageCompressions = []string{"bz2", "gz", "lzma", "xz", "zst"}

var compressionsRe = `\.(` + strings.Join(PackageCompressions, "|") + `)`

type collectedFiles struct {
	binary, source, all []RepoPath
}

// ReadPackages reads packages from the directory hierarchy rooted at relArea.
// It returns the package set and whether any problem was encountered.
func ReadPackages(relArea string, opts *Options) (Packages, bool) {
	if opts == nil {
		opts = &Options{Strict: true}
	}
	result := false
	logx.Debug("collecting packages from %s", relArea)

	collected := map[string]*collectedFiles{}
	for _, root := range append([]string{"noarch", "src"}, Arches...) {
		releasedir := filepath.Join(relArea, root)
		walk(releasedir, func(dirpath string, files []string) {
			if collectFilesPackageDir(collected, relArea, dirpath, files, opts.Strict) {
				result = true
			}
		})
	}

	logx.Debug("reading packages from %s", relArea)
	packages := Packages{}
	var names []string
	for p := range collected {
		names = append(names, p)
	}
	sort.Strings(names)
	for _, p := range names {
		fl := collected[p]
		for _, kind := range []Kind{Binary, Source} {
			var files []RepoPath
			if kind == Binary {
				files = fl.binary
			} else {
				files = fl.source
			}
			if len(files) == 0 {
				continue
			}
			files = append(append([]RepoPath(nil), files...), fl.all...)
			if readOnePackage(packages, p, relArea, files, kind, false, opts.Strict) {
				result = true
			}
		}
	}
	logx.Debug("%d packages read from %s", len(packages), relArea)
	return packages, result
}

// walk is os.walk(top, followlinks=True): top-down, directories visited in
// sorted order, symlinks to directories followed (with loop protection).
func walk(top string, fn func(dirpath string, files []string)) {
	seen := map[string]bool{}
	var rec func(dir string)
	rec = func(dir string) {
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			if seen[real] {
				return
			}
			seen[real] = true
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		var dirs, files []string
		for _, e := range entries {
			full := filepath.Join(dir, e.Name())
			isDir := e.IsDir()
			if e.Type()&os.ModeSymlink != 0 {
				if st, err := os.Stat(full); err == nil && st.IsDir() {
					isDir = true
				}
			}
			if isDir {
				dirs = append(dirs, e.Name())
			} else {
				files = append(files, e.Name())
			}
		}
		fn(dir, files)
		for _, d := range dirs {
			rec(filepath.Join(dir, d))
		}
	}
	if st, err := os.Stat(top); err == nil && st.IsDir() {
		rec(top)
	}
}

// lvl is the level a problem is logged at: an error in strict (calm) mode,
// otherwise a warning, or info (shown with -v) for quiet problems.
func lvl(calmStrict, quiet bool) logx.Level {
	switch {
	case calmStrict:
		return logx.ERROR
	case quiet:
		return logx.INFO
	}
	return logx.WARNING
}

func collectFilesPackageDir(collected map[string]*collectedFiles, basedir, dirpath string, files []string, calmStrict bool) bool {
	relpath, err := filepath.Rel(basedir, dirpath)
	if err != nil {
		return false
	}
	relpath = filepath.ToSlash(relpath)

	// skip over <arch>/release/ directories
	if strings.Count(relpath, "/") < 2 {
		return false
	}
	parts := strings.SplitN(relpath, "/", 3)
	arch, release, pkgpath := parts[0], parts[1], parts[2]
	if release != "release" {
		logx.Log(lvl(calmStrict, false), "unexpected directory %s (expected <arch>/release/...)", dirpath)
		return calmStrict
	}

	// the package name is always the directory name
	p := filepath.Base(dirpath)

	// ignore dotfiles, backup files and checksum files
	var kept []string
	for _, f := range files {
		if strings.HasPrefix(f, ".") || strings.HasSuffix(f, ".bak") || f == "sha512.sum" {
			continue
		}
		kept = append(kept, f)
	}
	files = kept

	hasHint := false
	for _, f := range files {
		if strings.HasSuffix(f, ".hint") {
			hasHint = true
			break
		}
	}
	if !hasHint {
		if len(files) > 0 {
			logx.Log(lvl(calmStrict, false), "no .hint files in %s but has files: %s", dirpath, strings.Join(files, ", "))
			return calmStrict
		}
		return false
	}

	fl, ok := collected[p]
	if !ok {
		fl = &collectedFiles{}
		collected[p] = fl
	}

	hintRe := regexp.MustCompile(`^` + regexp.QuoteMeta(p) + `.*\.hint$`)
	tarRe := regexp.MustCompile(`^` + regexp.QuoteMeta(p) + `.*\.tar` + compressionsRe + `$`)

	var unexpected []string
	for _, f := range files {
		rp := RepoPath{arch, pkgpath, f}
		switch {
		case f == "override.hint":
			fl.all = append(fl.all, rp)
		case hintRe.MatchString(f):
			if strings.HasSuffix(f, "-src.hint") {
				fl.source = append(fl.source, rp)
			} else {
				fl.binary = append(fl.binary, rp)
			}
		case tarRe.MatchString(f):
			if strings.Contains(f, "-src.tar") {
				fl.source = append(fl.source, rp)
			} else {
				fl.binary = append(fl.binary, rp)
			}
		default:
			unexpected = append(unexpected, f)
		}
	}

	if len(unexpected) > 0 {
		logx.Log(lvl(calmStrict, true), "unexpected files in %s: %s", p, strings.Join(unexpected, ", "))
		return calmStrict
	}
	return false
}

var (
	pkgNameRe     = regexp.MustCompile(`^[\w\-._+]*$`)
	hyphenDigitRe = regexp.MustCompile(`-\d`)
	srcTarRe      = regexp.MustCompile(`-src.*\.tar`)
)

func containsRP(list []RepoPath, rp RepoPath) bool {
	for _, x := range list {
		if x == rp {
			return true
		}
	}
	return false
}

func readOnePackage(packages Packages, p, basedir string, files []RepoPath, kind Kind, strict, calmStrict bool) bool {
	warnings := false
	errFlag := false

	if !pkgNameRe.MatchString(p) {
		logx.Log(lvl(calmStrict, true), "package '%s' name contains illegal characters", p)
		if calmStrict {
			return true
		}
	}
	if hyphenDigitRe.MatchString(p) {
		logx.Log(lvl(calmStrict, true), "package '%s' name contains hyphen followed a digit", p)
		if calmStrict {
			return true
		}
	}
	if strings.HasSuffix(p, "-src") {
		logx.Log(lvl(calmStrict, true), "package '%s' name ends with '-src'", p)
		if calmStrict {
			return true
		}
	}

	pn := p
	if kind == Source {
		pn = p + "-src"
	}
	if _, ok := packages[pn]; ok {
		logx.Log(lvl(calmStrict, false), "duplicate package name %s", pn)
		return calmStrict
	}

	// collecting multiple copies of any filename is an error
	seen := map[string]bool{}
	dupSet := map[string]bool{}
	for _, f := range files {
		if seen[f.Fn] {
			dupSet[f.Fn] = true
		}
		seen[f.Fn] = true
	}
	if len(dupSet) > 0 {
		var dups []string
		for d := range dupSet {
			dups = append(dups, d)
		}
		sort.Strings(dups)
		for _, d := range dups {
			logx.Log(lvl(calmStrict, false), "Multiple %s files for package '%s'.  I can't handle that!", d, p)
		}
		if calmStrict {
			return true
		}
		// keep only the first copy of each filename
		seen = map[string]bool{}
		var uniq []RepoPath
		for _, f := range files {
			if !seen[f.Fn] {
				seen[f.Fn] = true
				uniq = append(uniq, f)
			}
		}
		files = uniq
	}

	// read any override.hint
	overrideHints := hint.NewHints()
	for i, rp := range files {
		if rp.Fn == "override.hint" {
			h := readHints(p, rp.Abs(basedir), hint.Override, false, calmStrict)
			if h == nil {
				logx.Log(lvl(calmStrict, false), "error parsing %s", rp.Fn)
				if calmStrict {
					return true
				}
				h = hint.NewHints()
			}
			overrideHints = h
			files = append(append([]RepoPath(nil), files[:i]...), files[i+1:]...)
			break
		}
	}

	type idx struct{ arch, vr string }
	tars := map[idx]*Tar{}
	hintFiles := map[idx]RepoPath{}
	vrSet := map[idx]bool{}
	var vrList []idx
	authPath := map[string]bool{}

	for _, rp := range files {
		f := rp.Fn
		var archRe string
		if kind == Source {
			archRe = `(-src)`
		} else if rp.Arch == "aarch64" {
			archRe = `(-` + regexp.QuoteMeta(rp.Arch) + `)`
		} else {
			archRe = `(-` + regexp.QuoteMeta(rp.Arch) + `|)`
		}

		re := regexp.MustCompile(`^` + regexp.QuoteMeta(p) + `-(.+)-(\d[0-9a-zA-Z._+]*)` + archRe + `\.(tar` + compressionsRe + `|hint)$`)
		m := re.FindStringSubmatch(f)
		if m == nil {
			logx.Log(lvl(calmStrict, false), "file '%s' in package '%s' doesn't follow naming convention", f, p)
			errFlag = errFlag || calmStrict
			continue
		}
		v, r := m[1], m[2]
		arch := strings.TrimPrefix(m[3], "-")
		if m[3] == "" {
			arch = rp.Arch
		}

		if strings.Contains(v, "-") {
			lvl := logx.ERROR
			if pastmistakes.Contains(pastmistakes.IllegalCharInVersion[p], v) || !calmStrict {
				lvl = logx.INFO
			} else {
				warnings = true
			}
			logx.Log(lvl, "file '%s' in package '%s' contains '-' in version", f, p)
		}

		if rs := []rune(v); len(rs) == 0 || !unicode.IsDigit(rs[0]) {
			if calmStrict {
				logx.Error("file '%s' in package '%s' has a version which doesn't start with a digit", f, p)
				warnings = true
			} else {
				logx.Info("file '%s' in package '%s' has a version which doesn't start with a digit", f, p)
			}
		}

		if !pkgNameRe.MatchString(v) {
			lvl := logx.ERROR
			if pastmistakes.Contains(pastmistakes.IllegalCharInVersion[p], v) || !calmStrict {
				lvl = logx.INFO
			} else {
				warnings = true
			}
			logx.Log(lvl, "file '%s' in package '%s' has a version which contains illegal characters", f, p)
		}

		vr := v + "-" + r
		it := idx{arch, vr}
		if !vrSet[it] {
			vrSet[it] = true
			vrList = append(vrList, it)
		}

		if !strings.HasSuffix(f, ".hint") {
			if !srcTarRe.MatchString(f) {
				if kind == Source {
					logx.Log(lvl(calmStrict, false), "source package '%s' has install archives", p)
					errFlag = errFlag || calmStrict
					continue
				}
			} else if kind == Binary {
				logx.Log(lvl(calmStrict, false), "package '%s' has source archives", p)
				errFlag = errFlag || calmStrict
				continue
			}

			if _, ok := tars[it]; ok {
				logx.Log(lvl(calmStrict, false), "package '%s' has more than one tar file for version '%s'", p, vr)
				errFlag = errFlag || calmStrict
				continue
			}

			abs := rp.Abs(basedir)
			st, err := os.Stat(abs)
			if err != nil {
				logx.Log(lvl(calmStrict, false), "cannot stat %s: %v", abs, err)
				errFlag = errFlag || calmStrict
				continue
			}
			t := &Tar{RP: rp, Size: st.Size(), MTime: st.ModTime().UnixNano(), Arch: arch}
			t.IsEmpty = tarcheck.IsEmpty(abs)
			t.SHA512 = sha512File(abs)
			tars[it] = t

			hintFn := p + "-" + vr + m[3] + ".hint"
			if !containsRP(files, RepoPath{rp.Arch, rp.Path, hintFn}) {
				logx.Log(lvl(calmStrict, false), "package %s has packages for version %s, but no %s", p, vr, hintFn)
				errFlag = errFlag || calmStrict
				continue
			}
		} else {
			if _, ok := hintFiles[it]; ok {
				logx.Log(lvl(calmStrict, false), "package '%s' has more than one hint file for version '%s'", p, vr)
				errFlag = errFlag || calmStrict
				continue
			}
			hintFiles[it] = rp
		}

		authPath[strings.SplitN(rp.Path, "/", 2)[0]] = true
	}

	if errFlag {
		return true
	}

	pkg := newPackage()
	for _, it := range vrList {
		rp, ok := hintFiles[it]
		if !ok {
			// cannot happen: a tar without hint is already an error above
			continue
		}
		hk := hint.PVR
		if kind == Source {
			hk = hint.SPVR
		}
		pvrHint := readHints(p, rp.Abs(basedir), hk, strict, calmStrict)
		if pvrHint == nil {
			logx.Log(lvl(calmStrict, false), "error parsing %s", rp.Fn)
			errFlag = errFlag || calmStrict
			continue
		}

		warnings = cleanHints(p, pvrHint, warnings, calmStrict)

		var ovr string
		if pvrHint.Has("version") {
			ovr = pvrHint.Str("version")
			pvrHint.SetStr("original-version", it.vr)
		} else if pvrHint.Has("epoch") {
			ovr = pvrHint.Str("epoch") + ":" + it.vr
			pvrHint.SetStr("original-version", it.vr)
		} else {
			ovr = it.vr
		}

		if pvrHint.Has("external-source") {
			pvrHint.SetStr("external-source", pvrHint.Str("external-source")+"-src")
		}

		var mtime int64
		if st, err := os.Stat(rp.Abs(basedir)); err == nil {
			mtime = st.ModTime().UnixNano()
		}
		ei := EditionIndex{it.arch, ovr}
		pkg.hints[ei] = &HintFile{RP: rp, MTime: mtime, Hints: pvrHint}
		if t, ok := tars[it]; ok {
			pkg.tarfiles[ei] = t
		}
	}

	if errFlag {
		return true
	}

	if len(pkg.hints) == 0 {
		// lenient mode: nothing usable left in this package
		logx.Warning("package '%s' has no usable versions, skipped", pn)
		return warnings
	}

	pkg.Name = pn
	pkg.OverrideHints = overrideHints
	pkg.AuthPath = authPath
	pkg.Kind = kind
	pkg.OrigName = p
	packages[pn] = pkg

	return warnings
}

// readHints parses a hint file and post-processes list-valued keys.
func readHints(p, fn string, kind hint.Kind, strict, calmStrict bool) *hint.Hints {
	res, err := hint.ParseFile(fn, kind, strict)
	if err != nil {
		logx.Error("package '%s': %v", p, err)
		logx.Error("errors while parsing hints for package '%s'", p)
		return nil
	}
	if len(res.Errors) > 0 {
		for _, l := range res.Errors {
			logx.Log(lvl(calmStrict, false), "package '%s': %s", p, l)
		}
		if calmStrict {
			logx.Error("errors while parsing hints for package '%s'", p)
			return nil
		}
		if len(res.Errors) == 1 && res.Errors[0] == "invalid UTF-8" {
			// parse again with the bad bytes replaced
			if data, err := os.ReadFile(fn); err == nil {
				res2 := hint.Parse([]byte(strings.ToValidUTF8(string(data), "\uFFFD")), kind, strict)
				for _, l := range res2.Errors {
					logx.Warning("package '%s': %s", p, l)
				}
				res = res2
			}
		}
		repairHints(p, res.Hints, kind)
	}
	for _, l := range res.Warnings {
		logx.Info("package '%s': %s", p, l)
	}
	h := res.Hints

	for _, k := range []string{"obsoletes", "provides", "conflicts", "build-depends"} {
		if h.Has(k) {
			v := pystr.Strip(h.Str(k))
			var list []string
			if v != "" {
				for _, i := range strings.Split(v, ",") {
					list = append(list, pystr.Strip(i))
				}
			}
			h.SetList(k, list)
		}
	}

	// 'depends' is generated from requires:
	h.SetList("depends", ProcessPackageConstraintList(h.Str("requires")))
	h.Delete("requires")

	if h.Has("disable-check") {
		h.SetList("disable-check", pystr.Split(h.Str("disable-check")))
	}
	return h
}

var (
	constraintStripRe = regexp.MustCompile(pystr.Re(`(.*)\s+\(.*?\)`))
	constraintSplitRe = regexp.MustCompile(pystr.Re(`\(.*?\)|\s+`))
)

// ProcessPackageConstraintList splits a requires: value into a sorted list of
// package names with optional version constraints.
func ProcessPackageConstraintList(pcl string) []string {
	deplist := map[string]string{}
	if strings.Contains(pcl, ",") {
		for _, r := range strings.Split(pcl, ",") {
			r = pystr.Strip(r)
			item := constraintStripRe.ReplaceAllString(r, "$1")
			deplist[item] = r
		}
	} else {
		// re.split with a capturing group: keep separators
		var pieces []string
		last := 0
		for _, loc := range constraintSplitRe.FindAllStringIndex(pcl, -1) {
			pieces = append(pieces, pcl[last:loc[0]], pcl[loc[0]:loc[1]])
			last = loc[1]
		}
		pieces = append(pieces, pcl[last:])

		item := ""
		haveItem := false
		for _, r := range pieces {
			r = pystr.Strip(r)
			if r == "" {
				continue
			}
			if strings.HasPrefix(r, "(") {
				if !haveItem {
					logx.Warning("constraint '%s' before any package", r)
				} else if strings.Contains(deplist[item], "(") {
					logx.Warning("multiple constraints after package %s", item)
				} else {
					deplist[item] = item + " " + r
				}
			} else {
				item = r
				haveItem = true
				if s, ok := pastmistakes.SubstituteDependency[r]; ok {
					deplist[item] = s
				} else {
					deplist[item] = r
				}
			}
		}
	}
	out := make([]string, 0, len(deplist))
	for _, v := range deplist {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

var stripVersionRe = regexp.MustCompile(pystr.Re(`(.*)\s+\(.*\)`))

// DeplistWithoutVersions drops version constraints from dependencies.
func DeplistWithoutVersions(dpl []string) []string {
	out := make([]string, len(dpl))
	for i, d := range dpl {
		out[i] = stripVersionRe.ReplaceAllString(d, "$1")
	}
	return out
}

var (
	sdescColonRe  = regexp.MustCompile(pystr.Re(`^"(.*?)(\s*:|\s+-)`))
	pkgBasenameRe = regexp.MustCompile(`^lib(.*?)(|-devel|\d*)$`)
)

func cleanHints(p string, h *hint.Hints, warnings, calmStrict bool) bool {
	if h.Has("sdesc") {
		if m := sdescColonRe.FindStringSubmatch(h.Str("sdesc")); m != nil {
			base := pkgBasenameRe.ReplaceAllString(p, "$1")
			if strings.HasPrefix(strings.ToUpper(base), strings.ToUpper(m[1])) {
				if calmStrict {
					logx.Error("package '%s' sdesc starts with '%s'; this is redundant as the UI will show both the package name and sdesc", p, m[1]+m[2])
					warnings = true
				} else {
					logx.Info("package '%s' sdesc starts with '%s'; this is redundant as the UI will show both the package name and sdesc", p, m[1]+m[2])
				}
			}
		}
	}
	return warnings
}

// sha512 helpers

var sumCache = map[string]map[string]string{}

var sumLineRe = regexp.MustCompile(pystr.Re(`^(\S+)\s+(?:\*|)(\S+)$`))

func sha512sumFileRead(sumFn string) map[string]string {
	if m, ok := sumCache[sumFn]; ok {
		return m
	}
	res := map[string]string{}
	f, err := os.Open(sumFn)
	if err != nil {
		sumCache[sumFn] = res
		return res
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
	for sc.Scan() {
		l := strings.TrimSuffix(sc.Text(), "\r")
		if m := sumLineRe.FindStringSubmatch(l); m != nil {
			res[m[2]] = m[1]
		} else {
			logx.Warning("bad line '%s' in checksum file %s", pystr.Strip(l), sumFn)
		}
	}
	sumCache[sumFn] = res
	return res
}

func sha512FileHash(fn string) string {
	f, err := os.Open(fn)
	if err != nil {
		logx.Error("cannot read %s: %v", fn, err)
		return ""
	}
	defer f.Close()
	h := sha512.New()
	if _, err := io.Copy(h, f); err != nil {
		logx.Error("cannot read %s: %v", fn, err)
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

func sha512File(fn string) string {
	dir, base := filepath.Split(fn)
	sumFn := filepath.Join(dir, "sha512.sum")
	if _, err := os.Stat(sumFn); err == nil {
		m := sha512sumFileRead(sumFn)
		if v, ok := m[base]; ok {
			return v
		}
		logx.Debug("no line for file %s in checksum file %s", base, sumFn)
	} else {
		logx.Debug("no sha512.sum in %s", filepath.Clean(dir))
	}
	s := sha512FileHash(fn)
	logx.Debug("computed sha512 hash for %s is %s", base, s)
	return s
}

// repairHints makes hints that failed calm's checks safe to write into
// setup.ini (lenient mode only).
func repairHints(p string, h *hint.Hints, kind hint.Kind) {
	for _, k := range []string{"sdesc", "ldesc", "message"} {
		if !h.Has(k) {
			continue
		}
		v := h.Str(k)
		if k == "message" {
			continue
		}
		inner := v
		if len(inner) >= 2 && strings.HasPrefix(inner, `"`) && strings.HasSuffix(inner, `"`) {
			inner = inner[1 : len(inner)-1]
		}
		// setup.ini has no escape character: an embedded double quote
		// would end the string early
		inner = strings.ReplaceAll(inner, `"`, "'")
		if k == "sdesc" {
			inner = strings.Join(pystr.Split(inner), " ")
		}
		h.SetStr(k, `"`+inner+`"`)
	}
	for _, k := range []string{"category", "requires", "depends", "obsoletes", "provides", "conflicts", "build-depends", "external-source", "version", "epoch"} {
		if h.Has(k) {
			h.SetStr(k, strings.Join(pystr.Split(h.Str(k)), " "))
		}
	}
	if kind == hint.PVR || kind == hint.SPVR {
		if !h.Has("category") || pystr.Strip(h.Str("category")) == "" {
			h.SetStr("category", "Misc")
		}
		if !h.Has("sdesc") {
			h.SetStr("sdesc", `"`+p+`"`)
		}
	}
}
