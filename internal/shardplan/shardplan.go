// Package shardplan splits packages into shards of about equal measured time.
package shardplan

import (
	"cmp"
	"slices"
)

// Assign splits pkgs into n shards, each sorted by path. Heaviest packages
// go first, each into the lightest shard so far. A package without a weight
// weighs the median of those with one, or 1 when none has. Duplicates in
// pkgs count once; weights for other packages are ignored. Some shards may
// be empty.
func Assign(pkgs []string, weights map[string]float64, n int) [][]string {
	pkgs = slices.Clone(pkgs)
	slices.Sort(pkgs)
	pkgs = slices.Compact(pkgs)
	fallback := median(pkgs, weights)
	weight := func(p string) float64 {
		if w, ok := weights[p]; ok {
			return w
		}
		return fallback
	}
	slices.SortStableFunc(pkgs, func(a, b string) int { return cmp.Compare(weight(b), weight(a)) })
	shards := make([][]string, n)
	load := make([]float64, n)
	for _, p := range pkgs {
		i := 0
		for j := range load {
			if load[j] < load[i] {
				i = j
			}
		}
		shards[i] = append(shards[i], p)
		load[i] += weight(p)
	}
	for i := range shards {
		if shards[i] == nil {
			shards[i] = []string{}
		}
		slices.Sort(shards[i])
	}
	return shards
}

// median is the median weight of the packages in pkgs that have one; 1 when
// none has.
func median(pkgs []string, weights map[string]float64) float64 {
	var ws []float64
	for _, p := range pkgs {
		if w, ok := weights[p]; ok {
			ws = append(ws, w)
		}
	}
	if len(ws) == 0 {
		return 1
	}
	slices.Sort(ws)
	mid := len(ws) / 2
	if len(ws)%2 == 1 {
		return ws[mid]
	}
	return (ws[mid-1] + ws[mid]) / 2
}
