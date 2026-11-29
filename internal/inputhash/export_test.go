package inputhash

import "sync"

// ExportTree is the digest of dir's tree as one hasher gives it to each of
// callers goroutines asking at once, every file read through digest.
func ExportTree(dir string, callers int, digest func(path string) string) []string {
	h := newHasher(digest)
	out := make([]string, callers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range callers {
		wg.Go(func() {
			<-start
			out[i] = h.tree(dir)
		})
	}
	close(start)
	wg.Wait()
	return out
}

// ExportDigestFile is a file's digest as a run takes it.
var ExportDigestFile = digestFile
