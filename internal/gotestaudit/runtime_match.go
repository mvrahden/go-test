package gotestaudit

import (
	"cmp"
	"slices"
	"strings"
)

type runtimeCaseKey struct {
	pkg, path string
	external  bool
}

func keyOfRuntimeCase(c *RuntimeCase) runtimeCaseKey {
	return runtimeCaseKey{c.Package, strings.Join(c.Path, "\x00"), c.External}
}

func (r *RuntimeComparison) compareSuites(base, head runtimeSide, moved map[runtimeCaseKey]bool) {
	for key, b := range base.suites {
		h := head.suites[key]
		if !b.observed && (h == nil || !h.observed) {
			continue
		}
		baseOK, headOK := r.suiteAvailable(b, SideBase), r.suiteAvailable(h, SideHead)
		if baseOK && headOK {
			r.compareMethods(b, h, moved)
		}
	}
	for key, h := range head.suites {
		if base.suites[key] == nil && h.observed {
			r.suiteAvailable(h, SideHead)
		}
	}
	if r.Compared == 0 && len(r.Rows)+len(r.Moves)+len(r.Unavailable) == 0 {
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

func (r *RuntimeComparison) compareMethods(base, head *runtimeSuite, moved map[runtimeCaseKey]bool) {
	for name, b := range base.methods {
		r.Unavailable = append(r.Unavailable, b.problems...)
		if h := head.methods[name]; h != nil {
			r.compareLeaves(b, h, moved)
		}
	}
	for _, h := range head.methods {
		r.Unavailable = append(r.Unavailable, h.problems...)
	}
}

func (r *RuntimeComparison) compareLeaves(base, head *runtimeMethod, moved map[runtimeCaseKey]bool) {
	rows := RuntimeRows{Method: head.RuntimeCase}
	canCompareRows := !base.uncertain && !head.uncertain && base.node != nil && head.node != nil
	for key, b := range base.leaves {
		h, found := head.leaves[key]
		switch {
		case found:
			r.compareAssertions(&b, &h)
		case canCompareRows && len(b.Path) > 2 && !moved[keyOfRuntimeCase(&b.RuntimeCase)]:
			c := b.RuntimeCase
			c.Rerun = head.Rerun
			rows.Missing = append(rows.Missing, c)
		}
	}
	if canCompareRows {
		for key, h := range head.leaves {
			_, found := base.leaves[key]
			if !found && len(h.Path) > 2 && !moved[keyOfRuntimeCase(&h.RuntimeCase)] {
				rows.New = append(rows.New, h.RuntimeCase)
			}
		}
	}
	if len(rows.Missing)+len(rows.New) > 0 {
		r.Rows = append(r.Rows, rows)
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

func sourceMoves(moves []runtimeSourceMove, base, head runtimeSide) []RuntimeMove {
	if len(moves) == 0 {
		return nil
	}
	haveBase, haveHead := base.leafIndex(), head.leafIndex()
	var out []RuntimeMove
	for i := range moves {
		move := &moves[i]
		for _, b := range haveBase {
			if b.Package != move.base.Package || b.External != move.base.External || !hasTestPrefix(b.Path, move.base.Path) {
				continue
			}
			target := move.head
			target.Path = append(slices.Clip(target.Path), b.Path[len(move.base.Path):]...)
			h, found := haveHead[keyOfRuntimeCase(&target)]
			if !found || len(b.Path) < 3 && len(h.Path) < 3 {
				continue
			}
			out = append(out, RuntimeMove{Base: b.RuntimeCase, Head: h.RuntimeCase})
		}
	}
	return out
}

func hasTestPrefix(path, prefix []string) bool {
	return len(path) >= len(prefix) && slices.Equal(path[:len(prefix)], prefix)
}

func (s *runtimeSide) leafIndex() map[runtimeCaseKey]runtimeLeaf {
	out := map[runtimeCaseKey]runtimeLeaf{}
	for _, suite := range s.suites {
		for _, method := range suite.methods {
			for _, leaf := range method.leaves {
				out[keyOfRuntimeCase(&leaf.RuntimeCase)] = leaf
			}
		}
	}
	return out
}

func sortRuntime(r *RuntimeComparison) {
	slices.SortFunc(r.Declines, func(a, b AssertionDecline) int { return compareRuntimeCases(&a.RuntimeCase, &b.RuntimeCase) })
	slices.SortFunc(r.Rows, func(a, b RuntimeRows) int { return compareRuntimeCases(&a.Method, &b.Method) })
	compareRow := func(a, b RuntimeCase) int { return compareRuntimeCases(&a, &b) }
	for i := range r.Rows {
		slices.SortFunc(r.Rows[i].Missing, compareRow)
		slices.SortFunc(r.Rows[i].New, compareRow)
	}
	slices.SortFunc(r.Moves, func(a, b RuntimeMove) int { return compareRuntimeCases(&a.Head, &b.Head) })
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
