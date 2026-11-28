//go:build unix

package inputhash_test

import (
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/mvrahden/go-test/internal/inputhash"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// outside writes the directory a link leads to, beside root's tree.
func outside(t *gotest.T, root string) {
	write(t, root, map[string]string{"outside/o.txt": "o\n", "outside/in/i.txt": "i\n"})
}

func plainWithLinks(t *gotest.T, root string) string {
	dir := filepath.Join(root, "plain")
	write(t, dir, regularTree)
	gotest.NoError(t, os.Symlink("a.txt", filepath.Join(dir, "alink")))
	gotest.NoError(t, os.Symlink("nowhere", filepath.Join(dir, "broken")))
	return dir
}

func linkOutside(t *gotest.T, root string) string {
	dir := filepath.Join(root, "links")
	write(t, dir, map[string]string{"x.txt": "x\n"})
	outside(t, root)
	gotest.NoError(t, os.Symlink(filepath.Join("..", "outside"), filepath.Join(dir, "dirlink")))
	return dir
}

func linkedRoot(t *gotest.T, root string) string {
	outside(t, root)
	gotest.NoError(t, os.MkdirAll(filepath.Join(root, "held"), 0o750))
	dir := filepath.Join(root, "held", "testdata")
	gotest.NoError(t, os.Symlink(filepath.Join("..", "outside"), dir))
	return dir
}

func linksBack(t *gotest.T, root string) string {
	dir := filepath.Join(root, "loop")
	write(t, dir, map[string]string{"x.txt": "x\n"})
	gotest.NoError(t, os.MkdirAll(filepath.Join(dir, "d"), 0o750))
	gotest.NoError(t, os.Symlink(".", filepath.Join(dir, "self")))
	gotest.NoError(t, os.Symlink(".", filepath.Join(dir, "again")))
	gotest.NoError(t, os.Symlink("..", filepath.Join(dir, "d", "up")))
	return dir
}

func specialFiles(t *gotest.T, root string) string {
	dir := filepath.Join(root, "special")
	write(t, dir, map[string]string{"x.txt": "x\n"})
	gotest.NoError(t, syscall.Mkfifo(filepath.Join(dir, "pipe"), 0o600))
	gotest.NoError(t, os.Symlink("pipe", filepath.Join(dir, "pipelink")))
	gotest.NoError(t, os.Symlink("/dev/zero", filepath.Join(dir, "zero")))
	return dir
}

func (s *InputHashTreeTestSuite) TestLinksAndSpecialFiles(t *gotest.T) {
	for sub, r := range gotest.Each(t, []struct {
		Desc  string
		build func(t *gotest.T, root string) string
		want  string
		reads int
	}{
		{Desc: "a file link and a dangling link", build: plainWithLinks, want: "a1dc5a4b10b015135b607a4fea170e7b", reads: 9},
		{Desc: "a link to a directory outside the tree", build: linkOutside, want: "adac922e2961d5bce194b41071473b93", reads: 3},
		{Desc: "the tree itself a link", build: linkedRoot, want: "8abe93c248123b5986e4a9b53e7fa90c", reads: 2},
		{Desc: "links back into the tree", build: linksBack, want: "5ae5dc45f67c2452a76cc0e936f06789", reads: 1},
		{Desc: "a pipe, a link to it and a link to a device", build: specialFiles, want: "ee0fe424663665387ac7fed197debbcd", reads: 4},
	}) {
		dir := r.build(sub, sub.TempDir())
		var mu sync.Mutex
		calls := 0
		counting := func(path string) string {
			mu.Lock()
			calls++
			mu.Unlock()
			return inputhash.ExportDigestFile(path)
		}
		done := make(chan []string, 1)
		gotest.Go(sub, func() { done <- inputhash.ExportTree(dir, 1, counting) })
		var got []string
		select {
		case got = <-done:
		case <-time.After(10 * time.Second):
			gotest.Fail(sub, "the tree is still being read after 10s")
		}
		gotest.Equal(sub, []string{r.want}, got)
		mu.Lock()
		read := calls
		mu.Unlock()
		gotest.Equal(sub, r.reads, read)
	}
}
