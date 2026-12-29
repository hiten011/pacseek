package pacseek

import (
	"slices"

	"github.com/Jguer/go-alpm/v2"
)

// requirement is a dependency of a package
type requirement struct {
	pkg      string
	dep      alpm.Depend
	optional bool
}

// collects the dependencies of all packages in the given DB's by the name of the dependency.
// ComputeRequiredBy and ComputeOptionalFor of go-alpm crash, they access memory that has already been freed
func getRequirements(dbs ...alpm.IDB) map[string][]requirement {
	required := map[string][]requirement{}
	for _, db := range dbs {
		for _, pkg := range db.PkgCache().Slice() {
			for _, dep := range pkg.Depends().Slice() {
				required[dep.Name] = append(required[dep.Name], requirement{pkg.Name(), dep, false})
			}
			for _, dep := range pkg.OptionalDepends().Slice() {
				required[dep.Name] = append(required[dep.Name], requirement{pkg.Name(), dep, true})
			}
		}
	}
	return required
}

// returns the names of packages that require a package, followed by the ones that optionally require it
func getRequiredBy(pkg alpm.IPackage, required map[string][]requirement) []string {
	provides := pkg.Provides().Slice()
	names := []string{pkg.Name()}
	for _, p := range provides {
		names = append(names, p.Name)
	}

	requiredBy := []string{}
	optionalFor := []string{}
	for _, name := range names {
		for _, req := range required[name] {
			if !satisfies(pkg.Name(), pkg.Version(), provides, req.dep) {
				continue
			}
			if req.optional {
				optionalFor = append(optionalFor, req.pkg+" (opt)")
			} else {
				requiredBy = append(requiredBy, req.pkg)
			}
		}
	}

	// a package can be found by its name and by what it provides
	slices.Sort(requiredBy)
	slices.Sort(optionalFor)
	return append(slices.Compact(requiredBy), slices.Compact(optionalFor)...)
}

// checks if a package satisfies a dependency, either by its name or by what it provides
func satisfies(name, version string, provides []alpm.Depend, dep alpm.Depend) bool {
	if name == dep.Name && versionSatisfies(version, dep) {
		return true
	}
	for _, p := range provides {
		if p.Name == dep.Name && (dep.Mod == alpm.DepModAny || (p.Mod == alpm.DepModEq && versionSatisfies(p.Version, dep))) {
			return true
		}
	}
	return false
}

// checks if a version satisfies a dependency
func versionSatisfies(version string, dep alpm.Depend) bool {
	if dep.Mod == alpm.DepModAny {
		return true
	}
	cmp := alpm.VerCmp(version, dep.Version)
	switch dep.Mod {
	case alpm.DepModEq:
		return cmp == 0
	case alpm.DepModGE:
		return cmp >= 0
	case alpm.DepModLE:
		return cmp <= 0
	case alpm.DepModGT:
		return cmp > 0
	case alpm.DepModLT:
		return cmp < 0
	}
	return false
}
