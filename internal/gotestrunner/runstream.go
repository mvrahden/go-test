package gotestrunner

import (
	"compress/gzip"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// HistoryStreams is how many of a checkout's newest records keep their
// stream beside them.
const HistoryStreams = 10

// A stream is written into a hidden file of the history while its run
// runs; the run's record keeps it as <record id>.jsonl.gz.
const (
	streamSuffix     = ".jsonl.gz"
	streamTempPrefix = ".stream-"
	// streamTempAge is how long a hidden stream stays: one a killed run left.
	streamTempAge = 24 * time.Hour
)

// RunStream is a run's go test -json stream, written gzip-compressed into
// a hidden file of its checkout's history until the record keeps it. It
// never fails a write: a stream that cannot be written is not kept.
type RunStream struct {
	mu     sync.Mutex
	dir    string
	f      *os.File
	gz     *gzip.Writer
	broken bool
	ended  bool
	kept   bool
}

// NewRunStream is the stream of a run made in dir; nil when the cache
// cannot be named. Its file is made at the first write.
func NewRunStream(dir string) *RunStream {
	root, err := cacheRoot()
	if err != nil {
		return nil
	}
	return newRunStreamIn(root, dir)
}

func newRunStreamIn(root, dir string) *RunStream {
	hdir, err := historyDirAbs(root, dir)
	if err != nil {
		return nil
	}
	return &RunStream{dir: hdir}
}

func (s *RunStream) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended || s.broken {
		return len(p), nil
	}
	if s.f == nil {
		if err := os.MkdirAll(s.dir, 0o755); err != nil {
			s.broken = true
			return len(p), nil
		}
		f, err := os.CreateTemp(s.dir, streamTempPrefix+"*"+streamSuffix)
		if err != nil {
			s.broken = true
			return len(p), nil
		}
		s.f = f
		s.gz, _ = gzip.NewWriterLevel(f, gzip.BestSpeed)
	}
	if _, err := s.gz.Write(p); err != nil {
		s.broken = true
	}
	return len(p), nil
}

// End closes the stream with the event that closes the run's -json stream
// with code, when it has a manifest; later writes are dropped.
func (s *RunStream) End(code int) {
	if s == nil {
		return
	}
	if line := runClosing(code); line != nil {
		_, _ = s.Write(line)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.endLocked()
}

func (s *RunStream) endLocked() {
	if s.ended {
		return
	}
	s.ended = true
	if s.f == nil {
		return
	}
	if err := errors.Join(s.gz.Close(), s.f.Close()); err != nil {
		s.broken = true
	}
}

// keepAs renames the stream to id's in the history and returns its path;
// "" when there is none to keep.
func (s *RunStream) keepAs(id string) string {
	if s == nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.endLocked()
	if s.f == nil || s.broken || s.kept {
		return ""
	}
	path := filepath.Join(s.dir, id+streamSuffix)
	if os.Rename(s.f.Name(), path) != nil {
		return ""
	}
	s.kept = true
	return path
}

// Discard removes the stream unless a record keeps it.
func (s *RunStream) Discard() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.endLocked()
	if s.f != nil && !s.kept {
		_ = os.Remove(s.f.Name())
	}
}

// pruneStreams keeps the streams of the newest HistoryStreams records of
// the history in dir and removes the others, and hidden streams older than
// streamTempAge. It touches no file but a stream of the history.
func pruneStreams(dir string, now time.Time) {
	names := historyNames(dir)
	newest := map[string]bool{}
	for _, name := range names[max(0, len(names)-HistoryStreams):] {
		newest[strings.TrimSuffix(name, ".json")] = true
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, streamSuffix) {
			continue
		}
		if strings.HasPrefix(name, streamTempPrefix) {
			if info, err := e.Info(); err == nil && now.Sub(info.ModTime()) > streamTempAge {
				_ = os.Remove(filepath.Join(dir, name))
			}
			continue
		}
		if !strings.HasPrefix(name, ".") && !newest[strings.TrimSuffix(name, streamSuffix)] {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
}

// keptStreamGone reports whether path names a stream kept in the history
// in hdir that is no longer there.
func keptStreamGone(hdir, path string) bool {
	if path == "" || filepath.Dir(path) != hdir || !strings.HasSuffix(path, streamSuffix) {
		return false
	}
	_, err := os.Stat(path)
	return errors.Is(err, os.ErrNotExist)
}
