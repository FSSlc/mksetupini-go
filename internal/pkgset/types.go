// Package pkgset reads a Cygwin release area, validates the package set and
// writes setup.ini (port of the relevant parts of calm/package.py).
package pkgset

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/liuchang/mksetupini-go/internal/hint"
	"github.com/liuchang/mksetupini-go/internal/pystr"
	"github.com/liuchang/mksetupini-go/internal/version"
)

// Kind of package.
type Kind int

const (
	Binary Kind = 1 // aka 'install'
	Source Kind = 2
)

// Importance classes.
type Importance int

const (
	ImpBase    Importance = 1
	ImpBasedep Importance = 2
	ImpNormal  Importance = 3
	ImpLeaf    Importance = 4
)

// Arches walked in the release area (common_constants.ARCHES).
var Arches = []string{"x86_64", "aarch64"}

// ArchivedArches are accepted for --arch but not walked.
var ArchivedArches = []string{"x86"}

// RepoPath is a path inside a package repository (relative to relarea).
type RepoPath struct {
	Arch, Path, Fn string
}

// Abs returns the path on disk, joined to basedir.
func (rp RepoPath) Abs(basedir string) string {
	return filepath.Join(basedir, rp.Arch, "release", filepath.FromSlash(rp.Path), rp.Fn)
}

// Rel returns the repository-relative path with '/' separators, as written
// to setup.ini.
func (rp RepoPath) Rel() string {
	return strings.Join([]string{rp.Arch, "release", rp.Path, rp.Fn}, "/")
}

// EditionIndex identifies an edition (arch + version-release).
type EditionIndex struct {
	Arch, VR string
}

func (e EditionIndex) String() string { return fmt.Sprintf("vr=%s, arch=%s", e.VR, e.Arch) }

// Less orders by setup version, then by arch.
func (e EditionIndex) Less(o EditionIndex) bool {
	if c := version.Compare(e.VR, o.VR); c != 0 {
		return c < 0
	}
	return e.Arch < o.Arch
}

func sortEditions(es []EditionIndex, reverse bool) []EditionIndex {
	out := append([]EditionIndex(nil), es...)
	if reverse {
		sort.SliceStable(out, func(i, j int) bool { return out[j].Less(out[i]) })
	} else {
		sort.SliceStable(out, func(i, j int) bool { return out[i].Less(out[j]) })
	}
	return out
}

// Tar is what we know about a tar file.
type Tar struct {
	RP         RepoPath
	SHA512     string
	Size       int64
	IsEmpty    bool
	IsUsed     bool
	Sourceless bool
	MTime      int64
	Arch       string
}

// HintFile is what we know about a hint file.
type HintFile struct {
	RP    RepoPath
	MTime int64
	Hints *hint.Hints
}

// Package is the information kept about one package.
type Package struct {
	Name     string
	OrigName string
	Kind     Kind

	tarfiles map[EditionIndex]*Tar
	hints    map[EditionIndex]*HintFile

	OverrideHints *hint.Hints
	NotForOutput  bool
	AuthPath      map[string]bool

	HasRequires     bool
	Obsolete        bool
	Orphaned        bool
	RDepends        map[string]bool
	BuildRDepends   map[string]bool
	ObsoletedBy     map[string]bool
	IsUsedBy        map[string]bool
	UnavailableArch map[string]bool
	BestVersion     *EditionIndex
	Importance      Importance
}

func newPackage() *Package {
	return &Package{
		tarfiles:        map[EditionIndex]*Tar{},
		hints:           map[EditionIndex]*HintFile{},
		OverrideHints:   hint.NewHints(),
		AuthPath:        map[string]bool{},
		RDepends:        map[string]bool{},
		BuildRDepends:   map[string]bool{},
		ObsoletedBy:     map[string]bool{},
		IsUsedBy:        map[string]bool{},
		UnavailableArch: map[string]bool{},
	}
}

// Editions returns all editions (sorted ascending, for determinism).
func (p *Package) Editions() []EditionIndex {
	var out []EditionIndex
	for k := range p.tarfiles {
		out = append(out, k)
	}
	return sortEditions(out, false)
}

// HasEdition reports whether the package has the edition.
func (p *Package) HasEdition(e EditionIndex) bool {
	_, ok := p.tarfiles[e]
	return ok
}

// ArchEditions returns editions for arch (including noarch).
func (p *Package) ArchEditions(arch string) []EditionIndex {
	var out []EditionIndex
	for _, k := range p.Editions() {
		if k.Arch == arch || k.Arch == "noarch" {
			out = append(out, k)
		}
	}
	return out
}

// EditionHints returns the hints of an edition.
func (p *Package) EditionHints(e EditionIndex) *hint.Hints {
	if h, ok := p.hints[e]; ok {
		return h.Hints
	}
	return nil
}

// EditionTar returns the tar of an edition.
func (p *Package) EditionTar(e EditionIndex) *Tar { return p.tarfiles[e] }

// SrcPackage returns the name of the source package for an edition.
func (p *Package) SrcPackage(e *EditionIndex, suffix bool) string {
	var spn string
	if p.Kind == Source {
		spn = p.Name
	} else {
		spn = p.Name + "-src"
		if e != nil {
			if h, ok := p.hints[*e]; ok && h.Hints.Has("external-source") {
				spn = h.Hints.Str("external-source")
			}
		}
	}
	if !suffix {
		spn = strings.TrimSuffix(spn, "-src")
	}
	return spn
}

// Arches returns the set of arches with editions, sorted.
func (p *Package) Arches() []string {
	set := map[string]bool{}
	for k := range p.tarfiles {
		set[k.Arch] = true
	}
	var out []string
	for a := range set {
		out = append(out, a)
	}
	sort.Strings(out)
	return out
}

// Packages is the package set, keyed by name.
type Packages map[string]*Package

// SortedNames returns names in plain (code point) order.
func (ps Packages) SortedNames() []string {
	var out []string
	for k := range ps {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// sortKey forces '!' first, '_' last, others case-insensitively.
func sortKey(k string) string {
	k = pystr.Lower(k)
	if k == "" {
		return k
	}
	switch k[0] {
	case '!':
		return "\x00" + k
	case '_':
		return string(rune(255)) + k
	}
	return k
}

// SortByKey sorts names using calm's sort_key.
func SortByKey(names []string) []string {
	out := append([]string(nil), names...)
	sort.SliceStable(out, func(i, j int) bool {
		return pystr.CompareRunes(sortKey(out[i]), sortKey(out[j])) < 0
	})
	return out
}

// Options mirrors the subset of mksetupini's argparse namespace used here.
type Options struct {
	Arch         string
	IniFile      string
	RelArea      string
	Release      string
	SetupVersion string
	DisableCheck []string
	IgnoreErrors bool
	// Strict reproduces calm exactly: version naming problems, missing source,
	// timestamp ordering and other validation problems are fatal. Without it
	// (the default) they are reported, read errors only skip the affected
	// packages, and setup.ini is still written.
	Strict bool
	// AllowAllAarch64 disables calm's temporary restriction which hides
	// non-base packages on aarch64 (default false = calm behaviour).
	AllowAllAarch64 bool
	// Timestamp, if non-zero, overrides the generation time (unix seconds).
	Timestamp int64
}

func (o *Options) disabled(check string) bool {
	for _, c := range o.DisableCheck {
		if c == check {
			return true
		}
	}
	return false
}
