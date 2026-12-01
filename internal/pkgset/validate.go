package pkgset

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/liuchang/mksetupini-go/internal/logx"
	"github.com/liuchang/mksetupini-go/internal/pastmistakes"
	"github.com/liuchang/mksetupini-go/internal/pystr"
	"github.com/liuchang/mksetupini-go/internal/version"
)

var (
	soversionPackageRe = regexp.MustCompile(`^(lib|girepository-).*[\d_.]+$|^libflint$`)
	pythonModuleRe     = regexp.MustCompile(`^python3\d+-.*`)
)

func sortedSet(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Validate validates the package set (port of validate_packages, without
// the maintainer-list check). It returns true when the set is valid.
func Validate(opts *Options, packages Packages) bool {
	errFlag := false

	// problem records a validation problem. In strict (calm) mode it is an
	// error which stops setup.ini being written; otherwise it is reported
	// (quiet problems only with -v) and generation goes on.
	problem := func(quiet bool) logx.Level {
		if opts.Strict {
			errFlag = true
			return logx.ERROR
		}
		if quiet {
			return logx.INFO
		}
		return logx.WARNING
	}

	if packages == nil {
		logx.Error("package set is empty")
		return false
	}

	// build the set of valid things to depends: on
	validRequires := map[string]bool{}
	for _, p := range packages.SortedNames() {
		po := packages[p]
		validRequires[p] = true
		for _, inst := range po.Editions() {
			h := po.EditionHints(inst)
			for _, x := range h.List("obsoletes") {
				validRequires[x] = true
			}
			for _, x := range h.List("provides") {
				validRequires[x] = true
			}
		}
		// reset computed package state
		po.HasRequires = false
		po.Obsolete = false
		po.RDepends = map[string]bool{}
		po.BuildRDepends = map[string]bool{}
		po.ObsoletedBy = map[string]bool{}
		po.Orphaned = false
		po.UnavailableArch = map[string]bool{}
	}

	// it's also valid to obsoletes: packages which have been removed
	validObsoletes := map[string]bool{}
	for k := range validRequires {
		validObsoletes[k] = true
	}

	type check struct {
		key, okmissing string
		valid          map[string]bool
		nonexistent    []string
	}
	checks := []check{
		{"depends", "missing-depended-package", validRequires, pastmistakes.NonexistentProvides},
		{"obsoletes", "missing-obsoleted-package", validObsoletes, nil},
		{"build-depends", "missing-build-depended-package", validRequires, pastmistakes.NonexistentBuildRequires},
	}

	for _, p := range packages.SortedNames() {
		po := packages[p]
		for _, inst := range po.Editions() {
			h := po.EditionHints(inst)
			for _, c := range checks {
				if len(h.List(c.key)) == 0 {
					continue
				}
				for _, r := range DeplistWithoutVersions(h.List(c.key)) {
					if c.key == "depends" && r != "cygwin-debuginfo" {
						po.HasRequires = true
					}

					if r == p {
						lvl := logx.WARNING
						if pastmistakes.Contains(pastmistakes.SelfRequires, p) {
							lvl = logx.DEBUG
						}
						logx.Log(lvl, "package '%s' version '%s' %s itself", p, inst, c.key)
					}

					if !c.valid[r] && !pastmistakes.Contains(pastmistakes.ExpiredProvides, r) && !pastmistakes.MatchAny(c.nonexistent, r) {
						if !opts.disabled(c.okmissing) {
							logx.Log(problem(false), "package '%s' version '%s' %s: '%s', but nothing satisfies that", p, inst, c.key, r)
						}
						continue
					}

					if c.key == "depends" {
						if rp, ok := packages[r]; ok {
							avail := map[string]bool{}
							for _, a := range rp.Arches() {
								avail[a] = true
							}
							if !avail["noarch"] {
								var required []string
								markUnavailable := false
								if inst.Arch != "noarch" {
									required = []string{inst.Arch}
								} else {
									required = Arches
									markUnavailable = true
								}
								for _, a := range required {
									if !avail[a] {
										if markUnavailable {
											po.UnavailableArch[a] = true
											logx.Debug("package '%s' version '%s' needs a '%s' compatible '%s', but nothing satisfies that, marked unavailable", p, inst, a, r)
										} else {
											logx.Log(problem(false), "package '%s' version '%s' needs a '%s' compatible '%s', but nothing satisfies that", p, inst, a, r)
										}
									}
								}
							}
						}
					}

					if rp, ok := packages[r]; ok && rp.Kind == Source {
						logx.Log(problem(false), "package '%s' version '%s' %s source package '%s'", p, inst, c.key, r)
					}
				}
			}

			if h.Has("external-source") {
				e := h.Str("external-source")
				if _, ok := packages[e]; !ok {
					logx.Log(problem(false), "package '%s' version '%s' refers to non-existent or errored external-source '%s'", p, inst, e)
				}
			}
		}
	}

	// some old packages are missing needed obsoletes:, add them
	mo := map[string][]string{}
	for _, e := range pastmistakes.MissingObsolete {
		mo[e.Pkg] = e.Obsoletes
	}
	for _, e := range pastmistakes.MissingObsolete {
		p := e.Pkg
		po, ok := packages[p]
		if !ok {
			continue
		}
		for _, inst := range po.Editions() {
			h := po.EditionHints(inst)
			obsoletes := h.List("obsoletes")
			var add func(needed []string)
			add = func(needed []string) {
				ns := append([]string(nil), needed...)
				sort.Strings(ns)
				for _, n := range ns {
					if !pastmistakes.Contains(obsoletes, n) {
						obsoletes = append(obsoletes, n)
						h.SetList("obsoletes", obsoletes)
						logx.Info("added 'obsoletes: %s' to package '%s' version '%s'", n, p, inst)
						logx.Info("this should be in fixed in the cygport packaging")
					}
					if sub, ok := mo[n]; ok {
						logx.Debug("recursing to examine obsoletions of '%s' for adding to '%s'", n, p)
						add(sub)
					}
				}
			}
			add(mo[p])
		}
	}

	for _, p := range packages.SortedNames() {
		po := packages[p]
		for _, inst := range po.Editions() {
			h := po.EditionHints(inst)
			obsoletes := h.List("obsoletes")
			if len(obsoletes) == 0 {
				continue
			}
			for _, o := range DeplistWithoutVersions(obsoletes) {
				if oo, ok := packages[o]; ok {
					oo.Obsolete = true
					for _, oinst := range oo.Editions() {
						oh := oo.EditionHints(oinst)
						if oh.Has("depends") {
							depends := oh.List("depends")
							if pastmistakes.Contains(depends, p) {
								var nd []string
								for _, d := range depends {
									if d != p {
										nd = append(nd, d)
									}
								}
								oh.SetList("depends", nd)
								logx.Debug("removed obsoleting '%s' from the depends: of package '%s' version '%s'", p, o, oinst)
							}
						}
					}
				} else {
					logx.Debug("can't ensure package '%s' doesn't depends: on obsoleting '%s'", o, p)
				}
			}
		}

		hasNonemptyInstall := false
		obsolete := false
		if po.Kind == Binary {
			for _, inst := range po.Editions() {
				if !po.EditionTar(inst).IsEmpty {
					hasNonemptyInstall = true
				}
				if strings.Contains(po.EditionHints(inst).Str("category"), "_obsolete") {
					obsolete = true
				}
			}
			if !hasNonemptyInstall && !po.HasRequires && !obsolete {
				if !po.NotForOutput {
					po.NotForOutput = true
					logx.Info("package '%s' has no non-empty install tarfiles and no dependencies, marking as 'not for output'", p)
				}
			} else {
				po.NotForOutput = false
			}
		}

		// identify a 'best' version: highest non-test, else highest
		iter := sortEditions(po.Editions(), true)
		po.BestVersion = nil
		for _, inst := range iter {
			if !po.EditionHints(inst).Has("test") {
				i := inst
				po.BestVersion = &i
				break
			}
		}
		if po.BestVersion == nil {
			if len(iter) > 0 {
				i := iter[0]
				po.BestVersion = &i
			} else {
				logx.Log(problem(false), "package '%s' doesn't have any versions", p)
			}
		}

		// error if the curr: version for each arch isn't the most recent
		// non-test: version
		for _, arch := range Arches {
			archEds := po.ArchEditions(arch)
			var cv *EditionIndex
			for _, v := range sortEditions(archEds, true) {
				if !po.EditionHints(v).Has("test") {
					vv := v
					cv = &vv
					break
				}
			}
			byMtime := append([]EditionIndex(nil), archEds...)
			sort.SliceStable(byMtime, func(i, j int) bool {
				return po.EditionTar(byMtime[i]).MTime > po.EditionTar(byMtime[j]).MTime
			})
			for _, v := range byMtime {
				if po.EditionHints(v).Has("test") {
					continue
				}
				if cv == nil || *cv != v {
					if cv != nil && po.EditionTar(v).MTime == po.EditionTar(*cv).MTime {
						continue
					}
					lvl := logx.DEBUG
					if !(po.OverrideHints.ListContains("disable-check", "curr-most-recent") || opts.disabled("curr-most-recent")) {
						lvl = problem(true)
					}
					cvs := "None"
					if cv != nil {
						cvs = cv.String()
					}
					logx.Log(lvl, "package '%s' ordering discrepancy in non-test versions: '%s' has most recent timestamp, but version '%s' is greatest", p, v, cvs)
				}
				break
			}
		}

		// sanity check any 'replace-versions' override
		if po.OverrideHints.Has("replace-versions") {
			for _, rv := range pystr.Split(po.OverrideHints.Str("replace-versions")) {
				bv := po.BestVersion
				if bv != nil && version.Compare(rv, bv.VR) <= 0 {
					logx.Warning("package '%s' replace-versions: uselessly lists version '%s', which is <= current version '%s'", p, rv, *bv)
				}
				for _, inst := range po.Editions() {
					if inst.VR == rv && bv != nil {
						if po.EditionHints(inst).Has("test") == po.EditionHints(*bv).Has("test") {
							logx.Warning("package '%s' replace-versions: lists version '%s', which is also available to install", p, rv)
						}
					}
				}
			}
		}

		if po.Kind == Binary && !po.NotForOutput {
			for _, inst := range po.Editions() {
				if !po.EditionTar(inst).IsEmpty {
					continue
				}
				h := po.EditionHints(inst)
				var expected []string
				if len(h.List("depends")) > 0 {
					expected = []string{"virtual", "_obsolete"}
				} else {
					expected = []string{"_obsolete"}
				}
				cat := strings.ToLower(h.Str("category"))
				none := true
				for _, c := range expected {
					if strings.Contains(cat, c) {
						none = false
					}
				}
				if none {
					lvl := logx.DEBUG
					if !(pastmistakes.Contains(pastmistakes.EmptyButNotObsolete[p], inst.VR) || h.ListContains("disable-check", "empty-obsolete")) {
						lvl = problem(true)
					}
					logx.Log(lvl, "package '%s' version '%s' has empty install tar file, but it's not in %s category", p, inst, pyList(expected))
				}
			}
		} else if po.Kind == Source {
			for _, inst := range po.Editions() {
				if po.EditionTar(inst).IsEmpty {
					lvl := logx.DEBUG
					if !(pastmistakes.Contains(pastmistakes.EmptySource[p], inst.VR) && strings.Contains(po.EditionHints(inst).Str("category"), "_obsolete")) {
						lvl = problem(true)
					}
					logx.Log(lvl, "package '%s' version '%s' has empty source tar file", p, inst)
				}
			}
		}
	}

	// build inverted relations
	for _, p := range packages.SortedNames() {
		po := packages[p]
		for _, inst := range po.Editions() {
			h := po.EditionHints(inst)
			for _, kv := range []struct {
				k   string
				set func(*Package) map[string]bool
			}{
				{"depends", func(x *Package) map[string]bool { return x.RDepends }},
				{"build-depends", func(x *Package) map[string]bool { return x.BuildRDepends }},
				{"obsoletes", func(x *Package) map[string]bool { return x.ObsoletedBy }},
			} {
				if !h.Has(kv.k) {
					continue
				}
				for _, dp := range DeplistWithoutVersions(h.List(kv.k)) {
					if dpo, ok := packages[dp]; ok {
						kv.set(dpo)[p] = true
					}
				}
			}
		}
	}

	for _, p := range packages.SortedNames() {
		if len(packages[p].ObsoletedBy) >= 2 {
			logx.Debug("package '%s' is obsoleted by more than one package: %s", p, strings.Join(sortedSet(packages[p].ObsoletedBy), ","))
		}
	}

	// verify a source tarfile exists for every install tarfile version
	for _, po := range packages {
		po.IsUsedBy = map[string]bool{}
	}
	for _, p := range packages.SortedNames() {
		po := packages[p]
		if po.Kind != Binary {
			continue
		}
		for _, inst := range po.Editions() {
			sourceless := false
			missingSource := true
			i := inst
			esP := po.SrcPackage(&i, true)
			if es, ok := packages[esP]; ok {
				srcInst := EditionIndex{"src", inst.VR}
				if es.HasEdition(srcInst) {
					es.EditionTar(srcInst).IsUsed = true
					es.IsUsedBy[p] = true
					missingSource = false
					if po.EditionHints(inst).Has("test") != es.EditionHints(srcInst).Has("test") {
						logx.Error("package '%s' version '%s' test: label mismatches source package '%s'", p, inst, esP)
					}
				}
			}
			if missingSource {
				if po.EditionTar(inst).IsEmpty {
					sourceless = true
					missingSource = false
				}
				if pastmistakes.Contains(pastmistakes.SelfSource, p) {
					sourceless = true
					missingSource = false
				}
			}
			po.EditionTar(inst).Sourceless = sourceless
			if missingSource {
				logx.Log(problem(true), "package '%s' version '%s' is missing source", p, inst)
			}
		}
	}

	// each non-empty source tarfile version needs a non-empty install tarfile
	for _, p := range packages.SortedNames() {
		po := packages[p]
		if po.Kind != Source {
			continue
		}
		for _, inst := range sortEditions(po.Editions(), true) {
			t := po.EditionTar(inst)
			if t.IsEmpty {
				continue
			}
			if strings.Contains(po.EditionHints(inst).Str("category"), "_obsolete") {
				continue
			}
			if !t.IsUsed {
				// (calm references an undefined variable here and crashes)
				logx.Log(problem(true), "package '%s' version '%s' source has no non-empty install tarfiles", p, inst)
			}
		}
	}

	// do all the packages which use this source package have the same
	// current version?
	for _, sourceP := range packages.SortedNames() {
		versions := map[EditionIndex][]string{}
		var order []EditionIndex
		for _, installP := range sortedSet(packages[sourceP].IsUsedBy) {
			ip, ok := packages[installP]
			if !ok {
				continue
			}
			if ip.Obsolete {
				continue
			}
			anyObs := false
			for _, inst := range ip.Editions() {
				if strings.Contains(ip.EditionHints(inst).Str("category"), "_obsolete") {
					anyObs = true
				}
			}
			if anyObs {
				continue
			}
			if soversionPackageRe.MatchString(installP) {
				continue
			}
			if pythonModuleRe.MatchString(installP) {
				continue
			}
			if ip.BestVersion == nil {
				continue
			}
			// (calm's condition, reproduced as written)
			if !ip.EditionHints(*ip.BestVersion).Has("test") {
				continue
			}
			if ip.SrcPackage(ip.BestVersion, true) != sourceP {
				continue
			}
			if pastmistakes.Contains(pastmistakes.NonuniqueVersions, installP) || ip.EditionHints(*ip.BestVersion).ListContains("disable-check", "unique-version") {
				continue
			}
			bv := *ip.BestVersion
			if _, ok := versions[bv]; !ok {
				order = append(order, bv)
			}
			versions[bv] = append(versions[bv], installP)
		}

		if len(versions) > 1 {
			sort.SliceStable(order, func(i, j int) bool { return len(versions[order[i]]) > len(versions[order[j]]) })
			var out []string
			mostCommon := true
			for _, v := range order {
				if mostCommon && len(versions[v]) != 1 {
					out = append(out, fmt.Sprintf("%s (%d others)", v, len(versions[v])))
				} else {
					out = append(out, fmt.Sprintf("%s (%s)", v, strings.Join(versions[v], ",")))
				}
				mostCommon = false
			}
			for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
				out[i], out[j] = out[j], out[i]
			}
			logx.Log(problem(true), "install packages from source package '%s' have non-unique current versions %s", packages[sourceP].OrigName, strings.Join(out, ", "))
		}
	}

	// (validate_package_maintainers is not ported: no --pkglist)

	assignImportance(packages)

	// calm: temporarily mark all packages not of base or basedep importance
	// unavailable on aarch64
	if !opts.AllowAllAarch64 {
		for _, po := range packages {
			if po.Importance >= ImpNormal {
				po.UnavailableArch["aarch64"] = true
			}
		}
	}

	return !errFlag
}

func pyList(l []string) string {
	q := make([]string, len(l))
	for i, s := range l {
		q[i] = "'" + s + "'"
	}
	return "[" + strings.Join(q, ", ") + "]"
}

func assignImportance(packages Packages) {
	for _, po := range packages {
		po.Importance = ImpLeaf
	}

	for _, p := range packages.SortedNames() {
		po := packages[p]
		if po.BestVersion == nil {
			continue
		}
		h := po.EditionHints(*po.BestVersion)
		es, hasES := h.Str("external-source"), h.Has("external-source")
		normal := len(po.BuildRDepends) > 0
		if !normal {
			for rd := range po.RDepends {
				rpo := packages[rd]
				if !hasES || rpo.SrcPackage(rpo.BestVersion, true) != es {
					normal = true
					break
				}
			}
		}
		if normal {
			po.Importance = ImpNormal
		}
	}

	var recursiveBasedep func(po *Package)
	recursiveBasedep = func(po *Package) {
		if po.BestVersion == nil {
			return
		}
		for _, r := range DeplistWithoutVersions(po.EditionHints(*po.BestVersion).List("depends")) {
			if rp, ok := packages[r]; ok {
				if rp.Importance >= ImpNormal {
					rp.Importance = ImpBasedep
					recursiveBasedep(rp)
				}
			}
		}
	}

	isBase := func(po *Package) bool {
		if po.BestVersion == nil {
			return false
		}
		for _, c := range pystr.Split(strings.ToLower(po.EditionHints(*po.BestVersion).Str("category"))) {
			if c == "base" {
				return true
			}
		}
		return false
	}

	names := packages.SortedNames()
	for _, p := range names {
		if isBase(packages[p]) {
			recursiveBasedep(packages[p])
		}
	}
	for _, p := range names {
		if isBase(packages[p]) {
			packages[p].Importance = ImpBase
		}
	}
	for _, p := range names {
		po := packages[p]
		if po.Kind == Source {
			for ip := range po.IsUsedBy {
				if packages[ip].Importance < po.Importance {
					po.Importance = packages[ip].Importance
				}
			}
		}
	}
}

// PackagesWarnings issues warnings about packages with no curr version.
func PackagesWarnings(opts *Options, packages Packages) {
	for _, p := range packages.SortedNames() {
		po := packages[p]
		for _, arch := range po.Arches() {
			hasCurr := false
			for _, inst := range po.ArchEditions(arch) {
				if !po.EditionHints(inst).Has("test") {
					hasCurr = true
					break
				}
			}
			if !hasCurr {
				disabled := opts.disabled("missing-curr")
				if po.BestVersion != nil && po.EditionHints(*po.BestVersion).ListContains("disable-check", "missing-curr") {
					disabled = true
				}
				if !disabled {
					logx.Warning("package '%s' doesn't have any non-test versions for arch '%s' (i.e. no curr: version)", p, arch)
				}
			}
		}
	}
}
