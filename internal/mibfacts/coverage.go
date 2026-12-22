package mibfacts

import (
	"cmp"
	"slices"
)

// ModuleCoverage is how much of one MIB module a walk answers.
type ModuleCoverage struct {
	Module string
	// Answered counts the module's readable objects with at least one instance
	// in the walk; Readable counts all of them, obsolete ones aside.
	Answered int
	Readable int
}

// Coverage scores a walk against every module it answers any object of,
// ordered by module name. A module the walk never touches is left out: a
// switch that serves no Printer-MIB is not a thin switch.
func (f *Facts) Coverage(oids []string) []ModuleCoverage {
	answered := map[*Object]bool{}
	for _, oid := range oids {
		if object, _ := f.find(oid); object != nil && object.expected() {
			answered[object] = true
		}
	}

	byModule := map[string]*ModuleCoverage{}
	for _, object := range f.ordered {
		if !object.expected() {
			continue
		}
		score := byModule[object.Module]
		if score == nil {
			score = &ModuleCoverage{Module: object.Module}
			byModule[object.Module] = score
		}
		score.Readable++
		if answered[object] {
			score.Answered++
		}
	}

	var scores []ModuleCoverage
	for _, score := range byModule {
		if score.Answered > 0 {
			scores = append(scores, *score)
		}
	}
	slices.SortFunc(scores, func(left, right ModuleCoverage) int {
		return cmp.Compare(left.Module, right.Module)
	})

	return scores
}

func (o *Object) expected() bool {
	return o.Access == AccessReadable && !o.Obsolete
}
