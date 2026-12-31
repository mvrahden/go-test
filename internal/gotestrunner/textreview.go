package gotestrunner

import (
	"strings"

	"github.com/mvrahden/go-test/internal/protocol"
)

// textReview reads the counts file of one suite process in the same pass
// that judges vacuous leaves. A leaf is reported once at cleanup. Groups
// open before their first child and close after their last, so the stream
// placer can distinguish nested cases from names containing slashes.
type textReview struct {
	pkg      string
	capture  *reviewCapture
	placer   *protocol.Placer
	groups   map[string]int64
	root     string
	second   bool
	complete bool
}

func (r *textReview) observe(line *protocol.LeafCount) bool {
	if line.Failed || line.Assertions < 0 {
		return false
	}
	if name := line.Close; name != "" {
		n, open := r.groups[name]
		if !open || n == 0 || n != line.Children || line.Open != "" || line.Test != "" || line.Skipped != "" {
			return false
		}
		delete(r.groups, name)
		r.placer.Place("pass", name)
		r.complete = len(r.groups) == 0
		return true
	}

	var name string
	switch {
	case line.Open != "" && line.Test == "" && line.Skipped == "":
		name = line.Open
	case line.Open == "" && line.Test != "" && line.Skipped == "":
		name = line.Test
	case line.Open == "" && line.Test == "" && line.Skipped != "":
		name = line.Skipped
	default:
		return false
	}
	if line.Children != 0 || (len(r.groups) == 0 && (line.Open == "" || strings.Contains(name, "/"))) {
		return false
	}
	// Internal and external suites of the same name share a process.
	// Keep the placer across the two roots so their instances stay distinct.
	// A repeated run is ineligible for automatic review independently.
	if len(r.groups) == 0 {
		switch {
		case r.root == "":
			r.root = name
		case r.complete && r.root == name && !r.second:
			r.second = true
			r.complete = false
		default:
			return false
		}
	}
	pl := r.placer.Place("run", name)
	if pl.Guessed {
		return false
	}
	if pl.Parent != "" {
		if _, ok := r.groups[pl.Parent]; !ok {
			return false
		}
		r.groups[pl.Parent]++
	} else if len(r.groups) != 0 {
		return false
	}
	stamp := protocol.StampOf("run", pl)
	row := ReviewCase{Package: r.pkg, Test: name, Stamp: &stamp}
	switch {
	case line.Open != "":
		r.groups[name] = 0
	case line.Skipped != "":
		row.Skipped = true
		r.placer.Place("skip", name)
	default:
		n := int(line.Assertions)
		row.Assertions = &n
		r.placer.Place("pass", name)
	}
	return r.capture.add(row)
}
