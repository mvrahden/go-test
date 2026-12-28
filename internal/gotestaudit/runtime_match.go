package gotestaudit

import (
	"cmp"
	"slices"
)

func (r *RuntimeComparison) compareSuites(base, head runtimeSide) {
	for key, b := range base.suites {
		h := head.suites[key]
		if !b.observed && (h == nil || !h.observed) {
			continue
		}
		baseOK, headOK := r.suiteAvailable(b, SideBase), r.suiteAvailable(h, SideHead)
		if baseOK && headOK {
			r.compareMethods(b, h)
		}
	}
	for key, h := range head.suites {
		if base.suites[key] == nil && h.observed {
			r.suiteAvailable(h, SideHead)
		}
	}
	if r.Compared == 0 && len(r.Unavailable) == 0 {
		r.Reason = "the streams contain no common suite execution"
	}
}

func (r *RuntimeComparison) suiteAvailable(s *runtimeSuite, side string) bool {
	if s == nil {
		return false
	}
	if s.reason != "" {
		r.Unavailable = append(r.Unavailable, RuntimeUnavailable{RuntimeCase: s.RuntimeCase, Side: side, Reason: s.reason})
		return false
	}
	return true
}

func (r *RuntimeComparison) compareMethods(base, head *runtimeSuite) {
	for name, b := range base.methods {
		r.Unavailable = append(r.Unavailable, b.problems...)
		if h := head.methods[name]; h != nil {
			r.compareLeaves(b, h)
		}
	}
	for _, h := range head.methods {
		r.Unavailable = append(r.Unavailable, h.problems...)
	}
}

func (r *RuntimeComparison) compareLeaves(base, head *runtimeMethod) {
	for key, b := range base.leaves {
		if h, found := head.leaves[key]; found {
			r.compareAssertions(&b, &h)
		}
	}
}

func (r *RuntimeComparison) compareAssertions(b, h *runtimeLeaf) {
	switch {
	case b.count == nil:
		r.Unavailable = append(r.Unavailable, RuntimeUnavailable{RuntimeCase: h.RuntimeCase, Side: SideBase, Reason: "the leaf did not report an assertion count"})
	case h.count == nil:
		r.Unavailable = append(r.Unavailable, RuntimeUnavailable{RuntimeCase: h.RuntimeCase, Side: SideHead, Reason: "the leaf did not report an assertion count"})
	default:
		r.Compared++
		if *h.count < *b.count {
			r.Declines = append(r.Declines, AssertionDecline{RuntimeCase: h.RuntimeCase, Base: *b.count, Head: *h.count})
		}
	}
}

func sortRuntime(r *RuntimeComparison) {
	slices.SortFunc(r.Declines, func(a, b AssertionDecline) int { return compareRuntimeCases(&a.RuntimeCase, &b.RuntimeCase) })
	slices.SortFunc(r.Unavailable, func(a, b RuntimeUnavailable) int {
		return cmp.Or(compareRuntimeCases(&a.RuntimeCase, &b.RuntimeCase), cmp.Compare(a.Side, b.Side), cmp.Compare(a.Reason, b.Reason))
	})
}

func compareRuntimeCases(a, b *RuntimeCase) int {
	if order := cmp.Or(cmp.Compare(a.Package, b.Package), slices.Compare(a.Path, b.Path)); order != 0 {
		return order
	}
	switch {
	case a.External == b.External:
		return 0
	case a.External:
		return 1
	default:
		return -1
	}
}
