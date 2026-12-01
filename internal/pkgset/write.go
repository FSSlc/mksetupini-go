package pkgset

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/liuchang/mksetupini-go/internal/logx"
	"github.com/liuchang/mksetupini-go/internal/pastmistakes"
	"github.com/liuchang/mksetupini-go/internal/pystr"
)

const headerFmt = `# This file was automatically generated at %s.
#
# If you edit it, your edits will be discarded next time the file is
# generated.
#
# See https://sourceware.org/cygwin-apps/setup.ini.html for a description
# of the format.
`

// WriteSetupIni writes setup.ini to opts.IniFile.
func WriteSetupIni(opts *Options, packages Packages, arch string) error {
	logx.Debug("writing %s", opts.IniFile)
	var buf bytes.Buffer
	if err := RenderSetupIni(&buf, opts, packages, arch); err != nil {
		return err
	}
	// safety net: never write anything setup.exe's lexer stops on
	data, probs := SanitizeForSetup(buf.Bytes())
	logSetupProblems(probs, true)

	f, err := os.Create(opts.IniFile)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)
	if _, err := w.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := w.Flush(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// RenderSetupIni writes setup.ini content to w.
func RenderSetupIni(w io.Writer, opts *Options, packages Packages, arch string) error {
	if arch == "x86_64" || arch == "x86" {
		return writeCompatible(w, opts, packages, arch)
	}
	return writeModern(w, opts, packages, arch)
}

func writeHeader(w io.Writer, opts *Options, arch, minVersion string) {
	now := time.Now()
	if opts.Timestamp != 0 {
		now = time.Unix(opts.Timestamp, 0)
	}
	fmt.Fprintf(w, headerFmt, now.Local().Format("2006-01-02 15:04:05 MST"))
	if opts.Release != "" {
		fmt.Fprintf(w, "release: %s\n", opts.Release)
	}
	fmt.Fprintf(w, "arch: %s\n", arch)
	fmt.Fprintf(w, "setup-timestamp: %d\n", now.Unix())
	// this token exists in the lexer, but not in the grammar up until 2.878
	fmt.Fprintf(w, "include-setup: setup <2.878 not supported\n")
	fmt.Fprintf(w, "setup-minimum-version: %s\n", minVersion)
	if opts.SetupVersion != "" {
		fmt.Fprintf(w, "setup-version: %s\n", opts.SetupVersion)
	}
}

func upperFirst(s string) string {
	rs := []rune(s)
	if len(rs) == 0 {
		return s
	}
	return strings.ToUpper(string(rs[:1])) + string(rs[1:])
}

func writePackageHeader(w io.Writer, pn string, po *Package) {
	fmt.Fprintf(w, "\n@ %s\n", pn)
	h := po.EditionHints(*po.BestVersion)
	fmt.Fprintf(w, "sdesc: %s\n", h.Str("sdesc"))
	if h.Has("ldesc") {
		fmt.Fprintf(w, "ldesc: %s\n", h.Str("ldesc"))
	}
	category := h.Str("category")
	if po.Orphaned {
		category += " unmaintained"
	}
	cats := pystr.Split(category)
	for i, c := range cats {
		cats[i] = upperFirst(c)
	}
	fmt.Fprintf(w, "category: %s\n", strings.Join(cats, " "))
	if h.Has("message") {
		fmt.Fprintf(w, "message: %s\n", h.Str("message"))
	}
	if po.OverrideHints.Has("replace-versions") {
		fmt.Fprintf(w, "replace-versions: %s\n", po.OverrideHints.Str("replace-versions"))
	}
}

func tarLine(w io.Writer, p *Package, category string, inst EditionIndex) {
	t := p.EditionTar(inst)
	fmt.Fprintf(w, "%s: %s %d %s\n", category, t.RP.Rel(), t.Size, t.SHA512)
}

func writeBuildDepends(w io.Writer, po *Package, inst EditionIndex) {
	var bd []string
	for _, atom := range po.EditionHints(inst).List("build-depends") {
		if !strings.Contains(atom, "(") {
			bd = append(bd, atom)
		}
	}
	if len(bd) > 0 {
		fmt.Fprintf(w, "build-depends: %s\n", strings.Join(bd, ", "))
	}
}

func writeCompatible(w io.Writer, opts *Options, packages Packages, arch string) error {
	writeHeader(w, opts, arch, "2.903")

	for _, pn := range SortByKey(packages.SortedNames()) {
		po := packages[pn]
		if po.NotForOutput {
			continue
		}
		pkgArch := arch
		if po.Kind == Source {
			pkgArch = "src"
		}
		archEds := po.ArchEditions(pkgArch)
		if len(archEds) == 0 {
			continue
		}
		if po.BestVersion == nil {
			continue
		}

		writePackageHeader(w, pn, po)

		type vsec struct {
			inst EditionIndex
			tag  string
		}
		var vs []vsec

		var nontest, tests []EditionIndex
		for _, inst := range sortEditions(archEds, true) {
			if po.EditionHints(inst).Has("test") {
				tests = append(tests, inst)
			} else {
				nontest = append(nontest, inst)
			}
		}
		var curr, prev, test *EditionIndex
		if len(nontest) >= 1 {
			curr = &nontest[0]
			vs = append(vs, vsec{*curr, "curr"})
		}
		if len(nontest) >= 2 {
			prev = &nontest[1]
		}
		if len(tests) >= 1 {
			test = &tests[0]
		}

		versions := append([]EditionIndex(nil), archEds...)
		if po.Kind != Source {
			if sib, ok := packages[pn+"-src"]; ok {
				for _, inst := range sib.Editions() {
					found := false
					for _, v := range versions {
						if v.VR == inst.VR {
							found = true
							break
						}
					}
					if !found {
						versions = append(versions, inst)
					}
				}
			}
		}

		isSpecial := func(v EditionIndex) bool {
			return (curr != nil && v == *curr) || (prev != nil && v == *prev) || (test != nil && v == *test)
		}
		for _, v := range sortEditions(versions, true) {
			if isSpecial(v) {
				continue
			}
			level := "prev"
			if po.HasEdition(v) && po.EditionHints(v).Has("test") {
				level = "test"
			}
			vs = append(vs, vsec{v, level})
		}
		if prev != nil {
			vs = append(vs, vsec{*prev, "prev"})
		}
		if test != nil {
			vs = append(vs, vsec{*test, "test"})
		}
		if len(vs) == 0 {
			logx.Error("no output versions for package '%s'", pn)
		}

		for _, s := range vs {
			inst := s.inst
			if s.tag != "curr" {
				fmt.Fprintf(w, "[%s]\n", s.tag)
			}
			fmt.Fprintf(w, "version: %s\n", inst.VR)

			if po.Kind == Source {
				tarLine(w, po, "source", inst)
				writeBuildDepends(w, po, inst)
				continue
			}

			isEmpty := false
			if po.HasEdition(inst) {
				tarLine(w, po, "install", inst)
				isEmpty = po.EditionTar(inst).IsEmpty
			}

			i := inst
			s := po.SrcPackage(&i, true)
			if sp, ok := packages[s]; ok {
				srcInst := EditionIndex{"src", inst.VR}
				if sp.HasEdition(srcInst) {
					tarLine(w, sp, "source", srcInst)
					fmt.Fprintf(w, "srcpkg: %s\n", s)
				} else if !(isEmpty || pastmistakes.Contains(pastmistakes.SelfSource, sp.OrigName)) {
					logx.Warning("package '%s' version '%s' has no source in '%s'", pn, inst.VR, sp.OrigName)
				}
			}

			if po.HasEdition(inst) {
				h := po.EditionHints(inst)
				if d := h.List("depends"); len(d) > 0 {
					fmt.Fprintf(w, "depends2: %s\n", strings.Join(d, ", "))
				}
				if o := h.List("obsoletes"); len(o) > 0 {
					fmt.Fprintf(w, "obsoletes: %s\n", strings.Join(o, ", "))
				}
				if pr := h.List("provides"); len(pr) > 0 {
					all := append(append([]string(nil), pr...), h.List("obsoletes")...)
					fmt.Fprintf(w, "provides: %s\n", strings.Join(all, ", "))
				}
				if c := h.List("conflicts"); len(c) > 0 {
					fmt.Fprintf(w, "conflicts: %s\n", strings.Join(c, ", "))
				}
			}
		}
	}
	return nil
}

func writeModern(w io.Writer, opts *Options, packages Packages, arch string) error {
	writeHeader(w, opts, arch, "2.939")

	visible := map[string]bool{}
	for _, name := range packages.SortedNames() {
		po := packages[name]
		if po.UnavailableArch[arch] {
			continue
		}
		eds := po.ArchEditions(arch)
		if len(eds) > 0 {
			visible[po.Name] = true
		}
		for _, inst := range eds {
			i := inst
			s := po.SrcPackage(&i, true)
			if _, ok := packages[s]; s != "" && ok {
				visible[s] = true
			}
		}
	}

	for _, pn := range SortByKey(sortedSet(visible)) {
		po := packages[pn]
		if po.NotForOutput {
			continue
		}
		if po.BestVersion == nil {
			continue
		}
		writePackageHeader(w, pn, po)

		firstTag := true
		for _, inst := range sortEditions(po.Editions(), true) {
			if inst.Arch != arch && inst.Arch != "noarch" && inst.Arch != "src" {
				continue
			}
			var tag string
			switch {
			case po.EditionHints(inst).Has("test"):
				tag = "test"
			case firstTag:
				tag = "curr"
				firstTag = false
			default:
				tag = "prev"
			}
			fmt.Fprintf(w, "[%s]\n", tag)
			fmt.Fprintf(w, "version: %s\n", inst.VR)

			if po.Kind == Source {
				tarLine(w, po, "source", inst)
				writeBuildDepends(w, po, inst)
				continue
			}

			tarLine(w, po, "install", inst)
			isEmpty := po.EditionTar(inst).IsEmpty

			i := inst
			s := po.SrcPackage(&i, true)
			if sp, ok := packages[s]; ok {
				srcInst := EditionIndex{"src", inst.VR}
				if sp.HasEdition(srcInst) {
					fmt.Fprintf(w, "srcpkg: %s\n", s)
				} else if !(isEmpty || pastmistakes.Contains(pastmistakes.SelfSource, sp.OrigName)) {
					logx.Warning("package '%s' version '%s' has no source in '%s'", pn, inst.VR, sp.OrigName)
				}
			}

			h := po.EditionHints(inst)
			if d := h.List("depends"); len(d) > 0 {
				fmt.Fprintf(w, "depends2: %s\n", strings.Join(d, ", "))
			}
			if o := h.List("obsoletes"); len(o) > 0 {
				fmt.Fprintf(w, "obsoletes: %s\n", strings.Join(o, ", "))
			}
			if pr := h.List("provides"); len(pr) > 0 {
				fmt.Fprintf(w, "provides: %s\n", strings.Join(pr, ", "))
			}
			if c := h.List("conflicts"); len(c) > 0 {
				fmt.Fprintf(w, "conflicts: %s\n", strings.Join(c, ", "))
			}
		}
	}
	return nil
}
