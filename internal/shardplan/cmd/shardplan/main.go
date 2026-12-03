// Command shardplan prints one shard's packages, read as import paths from
// stdin, on one line. Usage:
//
//	shardplan -shard <i>/<n> -timings <file>
//
// The timings file is a JSON object of import path to seconds. Exit 2 is a
// usage error; exit 1 an empty shard, which a workflow would otherwise
// hand on as no packages, meaning all of them.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/mvrahden/go-test/internal/shardplan"
)

func main() {
	os.Exit(run())
}

func run() int {
	fs := flag.NewFlagSet("shardplan", flag.ContinueOnError)
	shard := fs.String("shard", "", "the shard to print, `i/n`")
	timings := fs.String("timings", "", "JSON object of import path to seconds")
	if err := fs.Parse(os.Args[1:]); err != nil {
		return 2
	}
	i, n, ok := parseShard(*shard)
	if !ok {
		fmt.Fprintf(os.Stderr, "shardplan: -shard %q is not i/n with 1 <= i <= n\n", *shard)
		return 2
	}
	weights, err := readTimings(*timings)
	if err != nil {
		fmt.Fprintf(os.Stderr, "shardplan: %v\n", err)
		return 2
	}
	var pkgs []string
	sc := bufio.NewScanner(os.Stdin)
	for sc.Scan() {
		if p := strings.TrimSpace(sc.Text()); p != "" {
			pkgs = append(pkgs, p)
		}
	}
	if err := sc.Err(); err != nil {
		fmt.Fprintf(os.Stderr, "shardplan: reading stdin: %v\n", err)
		return 2
	}
	got := shardplan.Assign(pkgs, weights, n)[i-1]
	if len(got) == 0 {
		fmt.Fprintf(os.Stderr, "shardplan: shard %d/%d is empty\n", i, n)
		return 1
	}
	fmt.Println(strings.Join(got, " "))
	return 0
}

func parseShard(s string) (i, n int, ok bool) {
	a, b, found := strings.Cut(s, "/")
	if !found {
		return 0, 0, false
	}
	i, errI := strconv.Atoi(a)
	n, errN := strconv.Atoi(b)
	return i, n, errI == nil && errN == nil && i >= 1 && i <= n
}

// readTimings reads a JSON object of numbers; null or any other value is
// refused.
func readTimings(path string) (map[string]float64, error) {
	data, err := os.ReadFile(path) //nolint:gosec // G304: the path is the caller's flag
	if err != nil {
		return nil, err
	}
	var weights map[string]float64
	if err := json.Unmarshal(data, &weights); err != nil || weights == nil {
		return nil, fmt.Errorf("%s is not a JSON object of numbers", path)
	}
	return weights, nil
}
