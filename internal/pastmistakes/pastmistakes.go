// Package pastmistakes carries calm's table of historical exceptions in the
// official Cygwin package repository (port of calm/past_mistakes.py).
//
// These only ever relax checks, so they are harmless for a private mirror.
package pastmistakes

import "regexp"

// IllegalCharInVersion lists packages with historical versions containing a
// hyphen, or other illegal character.
var IllegalCharInVersion = map[string][]string{
	"ctorrent":            {"1.3.4-dnh3.2"},
	"email":               {"3.2.1-git", "3.2.3-git"},
	"email-debuginfo":     {"3.2.1-git", "3.2.3-git"},
	"fdupes":              {"1.50-PR2"},
	"gendef":              {"1.0-svn2931"},
	"gendef-debuginfo":    {"1.0-svn2931"},
	"gt5":                 {"1.5.0~20111220+bzr29"},
	"libmangle":           {"1.0-svn2930"},
	"libmangle-debuginfo": {"1.0-svn2930"},
	"man-pages-posix":     {"2013-a"},
	"recode":              {"3.7-beta2"},
	"recode-debuginfo":    {"3.7-beta2"},
}

// SelfRequires: cygport places this into the requires of every debuginfo package.
var SelfRequires = []string{"cygwin-debuginfo"}

// SelfSource: packages which function as their own source.
var SelfSource = []string{"R_autorebase", "base-cygwin", "chere", "cygcheck-dep"}

// NonuniqueVersions: install packages allowed to differ in version from
// their siblings.
var NonuniqueVersions = []string{
	"bzr-debuginfo", "cgdb-debuginfo", "dolphin4", "gcc-java",
	"girepository-SpiceClientGtk2.0", "gnome-panel-doc", "gtk2.0-engines-svg",
	"kdepasswd", "kexi", "kfilereplace", "libcaca-doc", "libfltk-doc",
	"libgcj-common", "libical_cxx-devel", "libquota-devel", "libtxc_dxtn",
	"mingw64-i686-poppler-qt4", "mingw64-i686-spice-gtk2.0",
	"mingw64-x86_64-poppler-qt4", "mingw64-x86_64-spice-gtk2.0", "minizip",
	"mutter-doc", "ocaml-camlp4", "okular4-part", "python-spiceclientgtk",
	"sng-debuginfo", "sqlite3-zlib", "w3m-img",
}

// EmptyButNotObsolete: empty install packages that aren't obsolete.
var EmptyButNotObsolete = map[string][]string{
	"isl":     {"0.16.1-1"},
	"mbedtls": {"2.16.0-1"},
}

// MaintAnomalies (only used by the maintainer check, kept for completeness).
var MaintAnomalies = map[string][]string{
	"manlint": {"1.6g-2"},
}

// MissingObsoleteEntry preserves the declaration order of missing_obsolete.
type MissingObsoleteEntry struct {
	Pkg       string
	Obsoletes []string
}

// MissingObsolete: packages missing obsoletions (in source order).
var MissingObsolete = []MissingObsoleteEntry{
	{"filemanager-actions-debuginfo", []string{"caja-actions-debuginfo"}},
	{"guile2.2-debuginfo", []string{"guile-debuginfo"}},
	{"librsync-debuginfo", []string{"rdiff-debuginfo"}},
	{"man-db-debuginfo", []string{"man-debuginfo"}},
	{"procps-ng", []string{"procps"}},
	{"procps-ng-debuginfo", []string{"procps-debuginfo"}},
	{"python2-debuginfo", []string{"python-debuginfo"}},
	{"python-dbus-debuginfo", []string{"python3-dbus-debuginfo"}},
	{"rxvt-unicode-debuginfo", []string{"rxvt-unicode-X-debuginfo"}},
	{"spectacle-debuginfo", []string{"ksnapshot-debuginfo"}},
	{"xfce4-pulseaudio-plugin-debuginfo", []string{"xfce4-mixer-debuginfo"}},
	{"xfig-debuginfo", []string{"transfig-debuginfo"}},
}

// HistoricalProvides: obsoleted names removed before history was kept.
var HistoricalProvides = []string{
	"rdiff-debuginfo", "rxvt-unicode-X-debuginfo", "xfce4-mixer-debuginfo",
	"python3-dbus-debuginfo",
}

// NonexistentProvides: regex patterns of provides which don't exist.
var NonexistentProvides = append(append([]string{}, HistoricalProvides...),
	"python2", "python27", "python27-.*", "python-appindicator",
	"python-gconf2", "python-gnome2", "python-gnomevfs2", "python-gtk2.0",
	"python-keybinder", "python-pynotify", "python-vte", "python-wnck",
	"python-zeitgeist", "python2-avahi", "python2-ayatana_appindicator",
	"python2-gobject", "python2-ipaddr", "python2-libvirt", "python2-matemenu",
	"python2-pykde4", "python2-pyqt4", "python2-pyqt5",
	"python35", "python35-gi",
	"python36", "python36-tkinter", "python36-.*",
	"python37", "python37-tkinter",
	"glade3", "libtidy0_99_0",
	"_windows", `perl5_\d+`, `ruby_\d+`, `tl_\d+`, `tl_basic_\d+`,
)

// NonexistentBuildRequires: ditto, for build-depends.
var NonexistentBuildRequires = []string{
	"python-gobject-devel", "python2", "python27-.*", "python36", "python36-.*",
	"python37", "python37-devel", "python37-test",
}

// SubstituteDependency: forgotten provides and their replacements.
var SubstituteDependency = map[string]string{
	"python-avahi":       "python2-avahi",
	"python-cairo":       "python27-cairo",
	"python-chardet":     "python27-chardet",
	"python-dbus":        "python27-dbus",
	"python-docutils":    "python27-docutils",
	"python-fontforge":   "python2-fontforge",
	"python-gi":          "python27-gi",
	"python-gobject":     "python2-gobject",
	"python-jinja2":      "python27-jinja2",
	"python-lxml":        "python27-lxml",
	"python-marisa":      "python27-marisa",
	"python-numpy":       "python27-numpy",
	"python-pygments":    "python27-pygments",
	"python-pykde4":      "python2-pykde4",
	"python-pyqt4":       "python2-pyqt4",
	"python-rdflib":      "python27-rdflib",
	"python-reportlab":   "python27-reportlab",
	"python-twisted":     "python27-twisted",
	"python-xdg":         "python27-xdg",
	"python2-clang":      "python27-clang",
	"python2-dbus":       "python27-dbus",
	"python2-future":     "python27-future",
	"python2-gi":         "python27-gi",
	"python2-gv":         "python27-gv",
	"python2-imaging":    "python27-imaging",
	"python2-ipython":    "python27-ipython",
	"python2-jinja2":     "python27-jinja2",
	"python2-libxml2":    "python27-libxml2",
	"python2-lxml":       "python27-lxml",
	"python2-nghttp2":    "python27-nghttp2",
	"python2-numpy":      "python27-numpy",
	"python2-requests":   "python27-requests",
	"python2-setuptools": "python27-setuptools",
	"python2-six":        "python27-six",
	"python2-tkinter":    "python27-tkinter",
	"python2-wheel":      "python27-wheel",
	"python2-xdg":        "python27-xdg",
	"python2-yaml":       "python27-yaml",
}

// ExpiredProvides: provides which don't exist; dependents should expire.
var ExpiredProvides = []string{"python34", "python35", "python36"}

// EmptySource: known empty source packages.
var EmptySource = map[string][]string{
	"catgets-src":                 {"2.10.0-1"},
	"octave-octcdf-src":           {"1.1.7-99"},
	"perl-File-Slurp-Unicode-src": {"0.7.1-2"},
}

// Contains reports whether s is in list.
func Contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

var patCache = map[string]*regexp.Regexp{}

// MatchAny reports whether s fully matches any of the patterns
// (Python: re.match(pat + '$', s)).
func MatchAny(patterns []string, s string) bool {
	for _, p := range patterns {
		re, ok := patCache[p]
		if !ok {
			re = regexp.MustCompile(`^(?:` + p + `)$`)
			patCache[p] = re
		}
		if re.MatchString(s) {
			return true
		}
	}
	return false
}
