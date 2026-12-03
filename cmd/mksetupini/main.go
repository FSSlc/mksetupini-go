// mksetupini: make a setup.ini file from a collection of tarfiles and .hint
// files (a Go port of calm's mksetupini, index generation only).
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	flag "github.com/spf13/pflag"

	"github.com/liuchang/mksetupini-go/internal/compress"
	"github.com/liuchang/mksetupini-go/internal/hint"
	"github.com/liuchang/mksetupini-go/internal/logx"
	"github.com/liuchang/mksetupini-go/internal/pkgset"
	"github.com/liuchang/mksetupini-go/internal/pystr"
)

var version = "dev"

var disableCheckChoices = []string{
	"missing-curr", "missing-depended-package", "missing-obsoleted-package",
	"missing-required-package", "curr-most-recent", "missing-build-depended-package",
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

func run(argv []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("mksetupini", flag.ContinueOnError)
	fs.SortFlags = false
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintf(stderr, "usage: mksetupini --arch ARCH --inifile FILE [options]\n\nMake setup.ini\n\n")
		fs.PrintDefaults()
	}

	arch := fs.String("arch", "", "architecture: x86_64, aarch64 or x86 (required)")
	inifile := fs.StringP("inifile", "u", "", "output filename (required)")
	relarea := fs.String("releasearea", "/var/ftp/pub/cygwin", "release directory")
	disable := fs.StringSlice("disable-check", nil, "checks to disable {"+strings.Join(disableCheckChoices, ",")+"} (comma separated or repeated)")
	ignoreErrors := fs.Bool("ignore-errors", false, "with --strict: ignore errors while reading packages")
	strict := fs.Bool("strict", false, "behave exactly like calm: naming, missing source, timestamp ordering etc. are fatal errors")
	okmissing := fs.StringArray("okmissing", nil, "obsolete, use --disable-check")
	_ = fs.MarkHidden("okmissing")
	release := fs.String("release", "", "value for setup-release key")
	setupVersion := fs.String("setup-version", "", "value for setup-version key")
	stats := fs.Bool("stats", false, "show additional package statistics")
	verbose := fs.CountP("verbose", "v", "verbose output")
	compressList := fs.StringSlice("compress", nil, "also write compressed copies next to the inifile: xz,zst,bz2 (e.g. setup.xz)")
	allAarch64 := fs.Bool("no-aarch64-restriction", false, "do not hide non-base packages on aarch64 (calm currently does)")
	timestamp := fs.String("timestamp", os.Getenv("SOURCE_DATE_EPOCH"), "generation time as unix seconds (default: now, or $SOURCE_DATE_EPOCH)")
	showVersion := fs.Bool("version", false, "print version and exit")
	checkIni := fs.String("check-ini", "", "only check an existing setup.ini/.xz/.zst/.bz2 for characters setup.exe cannot parse, then exit")

	if err := fs.Parse(argv); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *showVersion {
		fmt.Println("mksetupini", version)
		return 0
	}

	prog := filepath.Base(os.Args[0])
	level := logx.WARNING
	if *verbose > 0 {
		level = logx.INFO
	}
	if *verbose > 1 {
		level = logx.DEBUG
	}
	logx.Setup(prog, level, stderr)

	if *checkIni != "" {
		return doCheckIni(*checkIni, os.Stdout)
	}

	valid := append([]string{}, pkgset.Arches...)
	valid = append(valid, pkgset.ArchivedArches...)
	if *arch == "" || *inifile == "" {
		fmt.Fprintln(stderr, "mksetupini: error: the following arguments are required: --arch, --inifile/-u")
		return 2
	}
	if !contains(valid, *arch) {
		fmt.Fprintf(stderr, "mksetupini: error: argument --arch: invalid choice: '%s' (choose from %s)\n", *arch, strings.Join(valid, ", "))
		return 2
	}

	dc := []string{}
	for _, c := range *disable {
		if !contains(disableCheckChoices, c) {
			fmt.Fprintf(stderr, "mksetupini: error: argument --disable-check: invalid choice: '%s' (choose from %s)\n", c, strings.Join(disableCheckChoices, ","))
			return 2
		}
		dc = append(dc, c)
	}
	for _, m := range *okmissing {
		if !contains([]string{"curr", "depended-package", "obsoleted-package", "required-package"}, m) {
			fmt.Fprintf(stderr, "mksetupini: error: argument --okmissing: invalid choice: '%s'\n", m)
			return 2
		}
		fmt.Fprintf(stderr, "Warning: --okmissing=%s is obsolete, use --disable-check=missing-%s instead\n", m, m)
		dc = append(dc, "missing-"+m)
	}
	implied := []string{"missing-depended-package", "missing-required-package"}
	for _, p := range implied {
		if contains(dc, p) {
			for _, c := range implied {
				if !contains(dc, c) {
					dc = append(dc, c)
				}
			}
		}
	}

	for _, c := range *compressList {
		if !contains(compress.Formats, c) {
			fmt.Fprintf(stderr, "mksetupini: error: argument --compress: invalid choice: '%s' (choose from %s)\n", c, strings.Join(compress.Formats, ","))
			return 2
		}
	}

	opts := &pkgset.Options{
		Arch:            *arch,
		IniFile:         *inifile,
		RelArea:         *relarea,
		Release:         *release,
		SetupVersion:    *setupVersion,
		DisableCheck:    dc,
		IgnoreErrors:    *ignoreErrors,
		Strict:          *strict,
		AllowAllAarch64: *allAarch64,
	}
	if *timestamp != "" {
		ts, err := strconv.ParseInt(*timestamp, 10, 64)
		if err != nil {
			fmt.Fprintf(stderr, "mksetupini: error: invalid --timestamp '%s'\n", *timestamp)
			return 2
		}
		opts.Timestamp = ts
	}

	return doMain(opts, *stats, *compressList)
}

func doMain(opts *pkgset.Options, stats bool, compressFormats []string) int {
	if st, err := os.Stat(opts.RelArea); err != nil || !st.IsDir() {
		logx.Error("release area %s is not a directory", opts.RelArea)
		return 1
	}
	packages, readErr := pkgset.ReadPackages(opts.RelArea, opts)
	if readErr {
		if opts.Strict && !opts.IgnoreErrors {
			logx.Error("errors reading package set, not writing setup.ini")
			return 1
		}
		if !opts.Strict {
			logx.Warning("problems reading package set; affected packages are skipped (use --strict for calm behaviour)")
		}
	}

	if !pkgset.Validate(opts, packages) {
		logx.Error("package set has errors, not writing setup.ini")
		return 1
	}

	pkgset.PackagesWarnings(opts, packages)

	if err := pkgset.WriteSetupIni(opts, packages, opts.Arch); err != nil {
		logx.Error("cannot write %s: %v", opts.IniFile, err)
		return 1
	}

	for _, f := range compressFormats {
		out, err := compress.WriteCompressed(opts.IniFile, f)
		if err != nil {
			logx.Error("cannot write compressed %s: %v", f, err)
			return 1
		}
		logx.Info("wrote %s", out)
	}
	// setup.exe prefers setup.zst > setup.xz > setup.bz2 > setup.ini, so a
	// stale compressed copy left over from a mirror hides the new index.
	for _, f := range compress.Formats {
		if contains(compressFormats, f) {
			continue
		}
		if old := compress.OutputName(opts.IniFile, f); fileExists(old) {
			logx.Warning("%s exists but was not regenerated; setup.exe prefers it over %s (use --compress %s or delete it)", old, filepath.Base(opts.IniFile), f)
		}
	}

	if stats {
		printStats(packages)
	}
	return 0
}

func printStats(packages pkgset.Packages) {
	hist := map[string]int{}
	var order []string
	for _, c := range hint.Categories {
		hist[strings.ToLower(c)] = 0
		order = append(order, strings.ToLower(c))
	}
	for _, name := range packages.SortedNames() {
		po := packages[name]
		if po.BestVersion == nil {
			continue
		}
		h := po.EditionHints(*po.BestVersion)
		if !h.Has("category") {
			continue
		}
		for _, c := range pystr.Split(h.Str("category")) {
			c = strings.ToLower(c)
			if _, ok := hist[c]; !ok {
				order = append(order, c)
			}
			hist[c]++
		}
	}
	sort.SliceStable(order, func(i, j int) bool { return hist[order[i]] > hist[order[j]] })
	for _, c := range order {
		fmt.Printf("%16s: %4d\n", c, hist[c])
	}
}

func doCheckIni(fn string, stdout io.Writer) int {
	data, err := compress.ReadMaybeCompressed(fn)
	if err != nil {
		logx.Error("cannot read %s: %v", fn, err)
		return 2
	}
	probs := pkgset.CheckSetupIni(data)
	for _, p := range probs {
		fmt.Fprintf(stdout, "line %d (package '%s'): character %+q outside quotes\n", p.Line, p.Package, p.Text)
	}
	if len(probs) > 0 {
		return 1
	}
	fmt.Fprintf(stdout, "%s: OK\n", fn)
	return 0
}

func fileExists(fn string) bool {
	st, err := os.Stat(fn)
	return err == nil && st.Mode().IsRegular()
}
