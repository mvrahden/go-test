package inputhash_test

import (
	"os"
	"path/filepath"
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
