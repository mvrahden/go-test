package gotestrunner_test

import (
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/mvrahden/go-test/internal/gotestrunner"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// RunStreamTestSuite: the stream a recorded run keeps beside its record.
type RunStreamTestSuite struct{}

func (s *RunStreamTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: 30 * time.Second}
}

// historyOf is the history directory of /work under cache.
func historyOf(t *gotest.T, cache string) string {
	dir, err := gotestrunner.ExportHistoryDirIn(cache, "/work")
	gotest.NoError(t, err)
	return dir
}

// namesIn are the names of the files in dir.
func namesIn(t *gotest.T, dir string) []string {
	entries, err := os.ReadDir(dir)
	gotest.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// gunzip is the content of the gzipped file at path.
func gunzip(t *gotest.T, path string) string {
	f, err := os.Open(path)
	gotest.NoError(t, err)
	defer f.Close()
	r, err := gzip.NewReader(f)
	gotest.NoError(t, err)
	data, err := io.ReadAll(r)
	gotest.NoError(t, err)
	return string(data)
}

// statErr is what stat says of path.
func statErr(path string) error {
	_, err := os.Stat(path)
	return err
}

// keepWithStream records a run of pkg at now whose stream holds text.
func keepWithStream(t *gotest.T, cache, pkg, text string, now time.Time) {
	stream := gotestrunner.ExportNewRunStreamIn(cache, "/work")
	_, err := io.WriteString(stream, text)
	gotest.NoError(t, err)
	gotest.NoError(t, gotestrunner.ExportSaveRunWithStreamIn(cache, runOf("/work", pkg, "pass"), now, stream))
}

func (s *RunStreamTestSuite) TestKeepingAStream(t *gotest.T) {
	t.It("renames it beside the record, which names it in the history and in last.json", func(it *gotest.T) {
		cache := it.TempDir()
		stream := gotestrunner.ExportNewRunStreamIn(cache, "/work")
		for _, line := range []string{`{"Action":"start"}` + "\n", `{"Action":"pass"}` + "\n"} {
			_, err := io.WriteString(stream, line)
			gotest.NoError(it, err)
		}
		gotest.NoError(it, gotestrunner.ExportSaveRunWithStreamIn(cache, runOf("/work", "a", "pass"), time.Now(), stream))
		hdir := historyOf(it, cache)
		kept := gotestrunner.ExportKeptRunsIn(cache, "/work")
		gotest.Len(it, kept, 1)
		want := filepath.Join(hdir, kept[0].ID+".jsonl.gz")
		gotest.Equal(it, want, kept[0].Record.EventsFile)
		gotest.Equal(it, `{"Action":"start"}`+"\n"+`{"Action":"pass"}`+"\n", gunzip(it, want))
		last, err := gotestrunner.ExportReadRecordIn(cache, "/work")
		gotest.NoError(it, err)
		gotest.Equal(it, want, last.EventsFile)
		gotest.Equal(it, []string{kept[0].ID + ".json", kept[0].ID + ".jsonl.gz"}, namesIn(it, hdir))
	})
	t.It("keeps none for a run that wrote no stream", func(it *gotest.T) {
		cache := it.TempDir()
		stream := gotestrunner.ExportNewRunStreamIn(cache, "/work")
		gotest.NoError(it, gotestrunner.ExportSaveRunWithStreamIn(cache, runOf("/work", "a", "pass"), time.Now(), stream))
		kept := gotestrunner.ExportKeptRunsIn(cache, "/work")
		gotest.Len(it, kept, 1)
		gotest.Empty(it, kept[0].Record.EventsFile)
		gotest.Equal(it, []string{kept[0].ID + ".json"}, namesIn(it, historyOf(it, cache)))
	})
	t.It("removes the hidden stream of a run it does not record", func(it *gotest.T) {
		cache := it.TempDir()
		stream := gotestrunner.ExportNewRunStreamIn(cache, "/work")
		_, err := io.WriteString(stream, "{}\n")
		gotest.NoError(it, err)
		hdir := historyOf(it, cache)
		hidden := namesIn(it, hdir)
		gotest.Len(it, hidden, 1)
		gotest.Regexp(it, `^\.stream-.*\.jsonl\.gz$`, hidden[0])
		stream.Discard()
		gotest.Empty(it, namesIn(it, hdir))
	})
	t.It("takes every write without an error where its file cannot be made", func(it *gotest.T) {
		root := filepath.Join(it.TempDir(), "file")
		gotest.NoError(it, os.WriteFile(root, nil, 0o600))
		stream := gotestrunner.ExportNewRunStreamIn(root, "/work")
		n, err := io.WriteString(stream, "{}\n")
		gotest.NoError(it, err)
		gotest.Equal(it, 3, n)
		stream.Discard()
	})
}

func (s *RunStreamTestSuite) TestBoundingTheStreams(t *gotest.T) {
	cache := t.TempDir()
	hdir := historyOf(t, cache)
	gotest.NoError(t, os.MkdirAll(hdir, 0o750))
	now := time.Now()
	old := filepath.Join(hdir, ".stream-old.jsonl.gz")
	fresh := filepath.Join(hdir, ".stream-fresh.jsonl.gz")
	other := filepath.Join(hdir, "notes.txt")
	for _, f := range []string{old, fresh, other} {
		gotest.NoError(t, os.WriteFile(f, nil, 0o600))
	}
	aged := now.Add(-gotestrunner.ExportStreamTempAge - time.Minute)
	gotest.NoError(t, os.Chtimes(old, aged, aged))
	elsewhere := filepath.Join(t.TempDir(), "events.json")
	gotest.NoError(t, os.WriteFile(elsewhere, nil, 0o600))
	n := gotestrunner.HistoryStreams + 2
	for i := range n {
		keepWithStream(t, cache, "p", "{}\n", now.Add(time.Duration(i)*time.Second))
	}
	kept := gotestrunner.ExportKeptRunsIn(cache, "/work")

	t.It("keeps the streams of the newest records only", func(it *gotest.T) {
		gotest.Len(it, kept, n)
		for i := range kept {
			path := filepath.Join(hdir, kept[i].ID+".jsonl.gz")
			err := statErr(path)
			if i < gotestrunner.HistoryStreams {
				gotest.NoError(it, err)
				gotest.Equal(it, path, kept[i].Record.EventsFile)
			} else {
				gotest.ErrorIs(it, err, os.ErrNotExist)
				gotest.Empty(it, kept[i].Record.EventsFile)
			}
		}
	})
	t.It("removes a hidden stream a day old, and nothing but streams of the history", func(it *gotest.T) {
		gotest.ErrorIs(it, statErr(old), os.ErrNotExist)
		for _, f := range []string{fresh, other, elsewhere} {
			gotest.NoError(it, statErr(f))
		}
	})
	t.It("lists an events file outside the history though it is gone", func(it *gotest.T) {
		c := it.TempDir()
		rec := runOf("/work", "a", "pass")
		rec.EventsFile = filepath.Join(it.TempDir(), "gone.json")
		gotest.NoError(it, gotestrunner.ExportSaveRunIn(c, rec, false, now))
		got := gotestrunner.ExportKeptRunsIn(c, "/work")
		gotest.Len(it, got, 1)
		gotest.Equal(it, rec.EventsFile, got[0].Record.EventsFile)
	})
	t.It("go with the records when they are cleared", func(it *gotest.T) {
		c := it.TempDir()
		keepWithStream(it, c, "a", "{}\n", now)
		removed, _ := gotestrunner.ExportClearRunsIn(c)
		gotest.Equal(it, 1, removed)
		gotest.ErrorIs(it, statErr(historyOf(it, c)), os.ErrNotExist)
	})
}
