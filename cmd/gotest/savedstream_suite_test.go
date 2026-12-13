package main_test

import (
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"

	main "github.com/mvrahden/go-test/cmd/gotest"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// SavedStreamTestSuite: a saved stream reads the same, gzipped or plain.
type SavedStreamTestSuite struct{}

func (s *SavedStreamTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true}
}

const savedLines = `{"Action":"start","Package":"m/a"}` + "\n" + `{"Action":"pass","Package":"m/a"}` + "\n"

// gzipped is text gzip-compressed.
func gzipped(t *gotest.T, text string) []byte {
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	_, err := w.Write([]byte(text))
	gotest.NoError(t, err)
	gotest.NoError(t, w.Close())
	return b.Bytes()
}

func (s *SavedStreamTestSuite) TestReadingAStream(t *gotest.T) {
	for sub, c := range gotest.Each(t, []struct {
		Desc string
		name string
		gz   bool
	}{
		{"plain", "events.json", false},
		{"gzipped under its kept name", "run.jsonl.gz", true},
		{"gzipped under any name", "events.json", true},
		{"plain under a gzip name", "events.jsonl.gz", false},
	}) {
		data := []byte(savedLines)
		if c.gz {
			data = gzipped(sub, savedLines)
		}
		path := filepath.Join(sub.TempDir(), c.name)
		gotest.NoError(sub, os.WriteFile(path, data, 0o600))
		got, err := main.ExportReadSavedStream(path)
		gotest.NoError(sub, err)
		gotest.Equal(sub, savedLines, got)
	}
}

func (s *SavedStreamTestSuite) TestAStreamThatCannotBeRead(t *gotest.T) {
	t.It("names the file whose gzip header is broken", func(it *gotest.T) {
		path := filepath.Join(it.TempDir(), "broken.jsonl.gz")
		gotest.NoError(it, os.WriteFile(path, []byte{0x1f, 0x8b, 0}, 0o600))
		_, err := main.ExportReadSavedStream(path)
		gotest.ErrorContains(it, err, path)
	})
	t.It("says a missing file is missing", func(it *gotest.T) {
		_, err := main.ExportReadSavedStream(filepath.Join(it.TempDir(), "none.json"))
		gotest.ErrorIs(it, err, os.ErrNotExist)
	})
}
