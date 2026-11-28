package inputhash_test

import (
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/mvrahden/go-test/internal/inputhash"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// InputHashTreeTestSuite: what a testdata tree's digest reads, and how often.
type InputHashTreeTestSuite struct{}

func (s *InputHashTreeTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: 30 * time.Second} // small trees; a read that hangs is given 10s
}

// write creates each of files, slash-relative, under root.
func write(t *gotest.T, root string, files map[string]string) {
	for rel, text := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		gotest.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		gotest.NoError(t, os.WriteFile(path, []byte(text), 0o600))
	}
}

// regularTree is a tree of regular files only, and its digest.
var regularTree = map[string]string{
	".hidden":        "dot\n",
	"Z/z.txt":        "z\n",
	"a.txt":          "a\n",
	"empty":          "",
	"sub/b.txt":      "b\n",
	"sub/deep/c.txt": "c\n",
	"sub.txt":        "s\n",
}

const regularDigest = "0d6116fdb45d3b73a409270e72c56948"

func (s *InputHashTreeTestSuite) TestATreeOfRegularFiles(t *gotest.T) {
	dir := t.TempDir()
	write(t, dir, regularTree)

	t.It("digests each file by its place and its bytes", func(it *gotest.T) {
		gotest.Equal(it, []string{regularDigest}, inputhash.ExportTree(dir, 1, inputhash.ExportDigestFile))
	})
}

func (s *InputHashTreeTestSuite) TestATreeSeveralAskForAtOnce(t *gotest.T) {
	dir := t.TempDir()
	write(t, dir, regularTree)

	t.It("reads each file once and gives every asker the same digest", func(it *gotest.T) {
		var mu sync.Mutex
		calls := map[string]int{}
		// The sleep keeps every asker waiting on the first one's read.
		digest := func(path string) string {
			mu.Lock()
			calls[path]++
			mu.Unlock()
			time.Sleep(50 * time.Millisecond)
			return inputhash.ExportDigestFile(path)
		}
		got := inputhash.ExportTree(dir, 8, digest)
		gotest.Len(it, got, 8)
		for _, sum := range got {
			gotest.Equal(it, regularDigest, sum)
		}
		for rel := range regularTree {
			path := filepath.Join(dir, filepath.FromSlash(rel))
			gotest.Equal(it, 1, calls[path], path)
		}
	})
}
