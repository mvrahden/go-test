package cli_test

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mvrahden/go-test/internal/testkit"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// CLIRunRecordsTestSuite: each run keeps its record in a bounded history
// that gotest runs lists, a saved stream among them.
type CLIRunRecordsTestSuite struct{}

func (s *CLIRunRecordsTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: time.Minute} // up to three runs of a staged module
}

// history lists the files of the tree's history, oldest first.
func (tr freshTree) history(t *gotest.T) []string {
	files, err := filepath.Glob(filepath.Join(tr.cache, "runs", "*", "history", "*.json"))
	gotest.NoError(t, err)
	return files
}

// keptRecord is the part of a kept record the suites read.
type keptRecord struct {
	EventsFile string
	Packages   []struct{ Package string }
}

func readKept(t *gotest.T, file string) keptRecord {
	data, err := os.ReadFile(file)
	gotest.NoError(t, err)
	var rec keptRecord
	gotest.NoError(t, json.Unmarshal(data, &rec))
	return rec
}

// streams lists the streams in the tree's history, hidden ones first.
func (tr freshTree) streams(t *gotest.T) []string {
	files, err := filepath.Glob(filepath.Join(tr.cache, "runs", "*", "history", "*.jsonl.gz"))
	gotest.NoError(t, err)
	return files
}

// gunzipFile is the content of the gzip-compressed file at path.
func gunzipFile(t *gotest.T, path string) string {
	data, err := os.ReadFile(path)
	gotest.NoError(t, err)
	r, err := gzip.NewReader(bytes.NewReader(data))
	gotest.NoError(t, err)
	out, err := io.ReadAll(r)
	gotest.NoError(t, err)
	return string(out)
}

// keptBeside reports whether path is the stream kept beside the record in
// file.
func keptBeside(file, path string) bool {
	return path == strings.TrimSuffix(file, ".json")+".jsonl.gz"
}

// allButLast are the lines of a stream but its last, the run's closing
// event, which a kept stream takes when the record is written.
func allButLast(stream string) []string {
	lines := strings.SplitAfter(strings.TrimSuffix(stream, "\n"), "\n")
	return lines[:len(lines)-1]
}

func (s *CLIRunRecordsTestSuite) TestThreeRuns(t *gotest.T) {
	tr := stageFresh(t)
	events := filepath.Join(t.TempDir(), "saved", "events.json")
	gotest.Equal(t, 0, tr.run(t, "./b/").Exit)
	streamed := tr.run(t, "-json", "./b/")
	gotest.Equal(t, 0, streamed.Exit)
	gotest.Equal(t, 0, tr.run(t, "-json", "--events-file="+events, "./b/", "./c/").Exit)
	files := tr.history(t)
	var kept []keptRecord
	for _, f := range files {
		kept = append(kept, readKept(t, f))
	}
	streams := tr.streams(t)
	var second string
	if len(kept) == 3 && kept[1].EventsFile != "" {
		second = gunzipFile(t, kept[1].EventsFile)
	}
	clean := tr.run(t, "clean", "--cache")
	after := tr.history(t)
	streamsAfter := tr.streams(t)
	last, err := filepath.Glob(filepath.Join(tr.cache, "runs", "*", "last.json"))
	gotest.NoError(t, err)

	t.When("three runs are made in one working directory, one with --events-file", func(w *gotest.T) {
		w.It("the history holds a record of each, the third naming its events file", func(it *gotest.T) {
			gotest.Len(it, kept, 3)
			gotest.Empty(it, kept[0].EventsFile)
			gotest.Len(it, kept[1].Packages, 1)
			third := kept[2]
			gotest.Equal(it, events, third.EventsFile)
			gotest.Len(it, third.Packages, 2)
		})
		w.It("the second, a -json run, names its stream, kept gzip-compressed beside its record", func(it *gotest.T) {
			gotest.Len(it, kept, 3)
			gotest.True(it, keptBeside(files[1], kept[1].EventsFile), "events file: %q", kept[1].EventsFile)
			gotest.Equal(it, allButLast(streamed.Stdout), allButLast(second))
			gotest.Regexp(it, `"Package":"gotest run",.*"RunLevel":true,"Result":\{"ExitCode":0,`, second[strings.LastIndex(strings.TrimSuffix(second, "\n"), "\n")+1:])
		})
		w.It("the history keeps no stream of the text run, nor of the run given --events-file", func(it *gotest.T) {
			gotest.Len(it, kept, 3)
			gotest.Equal(it, []string{kept[1].EventsFile}, streams)
		})
		w.It("gotest clean --cache removes them", func(it *gotest.T) {
			gotest.Equal(it, 0, clean.Exit, "stderr: %s", clean.Stderr)
			gotest.Contains(it, clean.Stderr, "removed the run records of 1 checkout from ")
			gotest.Empty(it, after)
			gotest.Empty(it, streamsAfter)
			gotest.Empty(it, last)
		})
	})
}

// seedHistory writes n records into the history of the run in dir, the
// first old days ago and the others minutes apart, an hour back.
func seedHistory(t *gotest.T, history string, n int, old time.Duration) {
	now := time.Now().UTC()
	for i := range n {
		at := now.Add(-time.Hour + time.Duration(i)*time.Second)
		if i == 0 {
			at = now.Add(-old)
		}
		name := fmt.Sprintf("%s-1-%08d.json", at.Format("20060102T150405.000000000Z"), i)
		gotest.NoError(t, os.WriteFile(filepath.Join(history, name), []byte("{}\n"), 0o600))
	}
}

func (s *CLIRunRecordsTestSuite) TestAFullHistory(t *gotest.T) {
	full, aged := stageFresh(t), stageFresh(t)
	for _, tr := range []freshTree{full, aged} {
		gotest.Equal(t, 0, tr.run(t, "./b/").Exit)
	}
	seedHistory(t, filepath.Dir(full.history(t)[0]), 49, 2*time.Hour)
	seedHistory(t, filepath.Dir(aged.history(t)[0]), 2, 31*24*time.Hour)
	fullBefore := full.history(t)
	agedOld := aged.history(t)[0]
	for _, tr := range []freshTree{full, aged} {
		gotest.Equal(t, 0, tr.run(t, "./b/").Exit)
	}
	fullAfter := full.history(t)

	t.When("a run is recorded beside 50 kept records, and in another directory beside one kept over 30 days", func(w *gotest.T) {
		w.It("the first history holds the newest 50", func(it *gotest.T) {
			gotest.Len(it, fullBefore, 50)
			gotest.Len(it, fullAfter, 50)
			gotest.Equal(it, fullBefore[1:], fullAfter[:49])
		})
		w.It("the second no longer holds the old one", func(it *gotest.T) {
			got := aged.history(it)
			gotest.Len(it, got, 3)
			gotest.NotContains(it, got, agedOld)
		})
	})
}

func (s *CLIRunRecordsTestSuite) TestTheStreamsOfAgentAndReportRuns(t *gotest.T) {
	tr := stageFresh(t)
	ran := map[string]int{}
	for _, r := range []struct {
		name string
		args []string
	}{
		{"agent", []string{"--agent", "./b/", "./d/"}},
		{"spec", []string{"spec", "./b/", "./d/"}},
		{"summary", []string{"summary", "./b/", "./d/"}},
	} {
		ran[r.name] = tr.run(t, r.args...).Exit
	}
	files := tr.history(t)
	type replay struct {
		file string
		exit int
		out  string
	}
	var replays []replay
	for _, f := range files {
		file := readKept(t, f).EventsFile
		run := tr.run(t, "summary", "--input="+file, "--format=json")
		replays = append(replays, replay{file, run.Exit, run.Stdout + run.Stderr})
	}

	t.When("a run rendered for an agent, spec and summary are recorded", func(w *gotest.T) {
		w.It("each record names its stream, kept beside it", func(it *gotest.T) {
			gotest.Equal(it, map[string]int{"agent": 1, "spec": 1, "summary": 1}, ran)
			gotest.Len(it, replays, 3)
			for i, r := range replays {
				gotest.True(it, keptBeside(files[i], r.file), "record %d names %q", i, r.file)
				gotest.Contains(it, gunzipFile(it, r.file), `"Test":"TestDTestSuite/TestFails"`)
			}
		})
		w.It("summary --input reads each stream as the run, with its exit code", func(it *gotest.T) {
			gotest.Len(it, replays, 3)
			for i, r := range replays {
				gotest.Equal(it, 1, r.exit, "record %d: %s", i, r.out)
				gotest.Contains(it, r.out, `"exitCode":1`)
				gotest.Contains(it, r.out, "TestFails")
			}
		})
	})
}

func (s *CLIRunRecordsTestSuite) TestStreamsPastTheNewest10(t *gotest.T) {
	tr := stageFresh(t)
	gotest.Equal(t, 0, tr.run(t, "./b/").Exit)
	history := filepath.Dir(tr.history(t)[0])
	gotest.NoError(t, os.Remove(tr.history(t)[0]))
	seedHistory(t, history, 10, time.Hour)
	for _, f := range tr.history(t) {
		gotest.NoError(t, os.WriteFile(strings.TrimSuffix(f, ".json")+".jsonl.gz", gzippedText(t, "{}\n"), 0o600))
	}
	old, now := filepath.Join(history, ".stream-old.jsonl.gz"), filepath.Join(history, ".stream-now.jsonl.gz")
	for _, f := range []string{old, now} {
		gotest.NoError(t, os.WriteFile(f, nil, 0o600))
	}
	dayAgo := time.Now().Add(-25 * time.Hour)
	gotest.NoError(t, os.Chtimes(old, dayAgo, dayAgo))
	gotest.Equal(t, 0, tr.run(t, "-json", "./b/").Exit)
	records := tr.history(t)
	streams := tr.streams(t)

	t.When("a -json run is recorded beside 10 records that kept their streams, a stream a run left a day ago and one left now", func(w *gotest.T) {
		w.It("the history keeps the streams of the newest 10 records only", func(it *gotest.T) {
			gotest.Len(it, records, 11)
			want := []string{now}
			for _, f := range records[1:] {
				want = append(want, strings.TrimSuffix(f, ".json")+".jsonl.gz")
			}
			gotest.Equal(it, want, streams)
		})
		w.It("removes the stream left a day ago and keeps the one left now", func(it *gotest.T) {
			gotest.NotContains(it, streams, old)
			gotest.Contains(it, streams, now)
		})
	})
}

// gzippedText is text gzip-compressed.
func gzippedText(t *gotest.T, text string) []byte {
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	_, err := w.Write([]byte(text))
	gotest.NoError(t, err)
	gotest.NoError(t, w.Close())
	return b.Bytes()
}

// runsDoc is the part of runs --format=json the suites read.
type runsDoc struct {
	Version    string `json:"version"`
	HistoryDir string `json:"historyDir"`
	Runs       []struct {
		ID         string `json:"id"`
		Imported   bool   `json:"imported"`
		EventsFile string `json:"eventsFile"`
		Manifest   struct {
			Args []string `json:"args"`
		} `json:"manifest"`
		Result struct {
			ExitCode  int             `json:"exitCode"`
			Tests     json.RawMessage `json:"tests"`
			Behaviors json.RawMessage `json:"behaviors"`
		} `json:"result"`
		Failed   []struct{ Package, Test string } `json:"failed"`
		Packages struct {
			Total, Current, Stale, Unknown int
		} `json:"packages"`
		Ran []ranPackage `json:"ran"`
	} `json:"runs"`
}

// ranPackage is a package a listed run judged.
type ranPackage struct {
	Package   string `json:"package"`
	Status    string `json:"status"`
	InputHash string `json:"inputHash"`
}

func (tr freshTree) runs(t *gotest.T, args ...string) (runsDoc, testkit.Run) {
	run := tr.run(t, append([]string{"runs", "--format=json"}, args...)...)
	gotest.Equal(t, 0, run.Exit, "stderr: %s", run.Stderr)
	var doc runsDoc
	gotest.NoError(t, json.Unmarshal([]byte(run.Stdout), &doc), "document: %s", run.Stdout)
	return doc, run
}

func (s *CLIRunRecordsTestSuite) TestTwoRunsListed(t *gotest.T) {
	tr := stageFresh(t)
	gotest.Equal(t, 1, tr.run(t, "./c/", "./d/").Exit)
	first := tr.lastRecord(t)
	tr.edit(t, "c/data.txt", "edited\n")
	gotest.Equal(t, 0, tr.run(t, "./b/").Exit)
	second := tr.lastRecord(t)
	doc, run := tr.runs(t)
	text := tr.run(t, "runs")

	t.When("gotest runs --format=json follows two runs, a package of the first changed since", func(w *gotest.T) {
		w.It("prints one document opening with version that lists both newest first, with manifest, result and failed units", func(it *gotest.T) {
			gotest.Regexp(it, `^\{"version":`, run.Stdout)
			gotest.Len(it, doc.Runs, 2)
			gotest.Equal(it, []string{"./b/"}, doc.Runs[0].Manifest.Args)
			gotest.Equal(it, 0, doc.Runs[0].Result.ExitCode)
			gotest.Empty(it, doc.Runs[0].Failed)
			gotest.Equal(it, []string{"./c/", "./d/"}, doc.Runs[1].Manifest.Args)
			gotest.Equal(it, 1, doc.Runs[1].Result.ExitCode)
			gotest.Equal(it, []struct{ Package, Test string }{{"fresh/d", "TestDTestSuite/TestFails"}}, doc.Runs[1].Failed)
		})
		w.It("counts the changed package of the first stale and every other package current", func(it *gotest.T) {
			gotest.Equal(it, struct{ Total, Current, Stale, Unknown int }{1, 1, 0, 0}, doc.Runs[0].Packages)
			gotest.Equal(it, struct{ Total, Current, Stale, Unknown int }{2, 1, 1, 0}, doc.Runs[1].Packages)
		})
		w.It("lists the packages each run judged, sorted, with their verdict and InputHash", func(it *gotest.T) {
			gotest.Len(it, doc.Runs, 2)
			gotest.Equal(it, []ranPackage{{"fresh/b", "pass", second["fresh/b"].InputHash}}, doc.Runs[0].Ran)
			gotest.Equal(it, []ranPackage{{"fresh/c", "pass", first["fresh/c"].InputHash}, {"fresh/d", "fail", first["fresh/d"].InputHash}}, doc.Runs[1].Ran)
			gotest.NotEmpty(it, first["fresh/c"].InputHash)
		})
		w.It("gives the text runs their behaviors and no test counts", func(it *gotest.T) {
			gotest.Len(it, doc.Runs, 2)
			gotest.Empty(it, doc.Runs[0].Result.Tests)
			gotest.Empty(it, doc.Runs[1].Result.Tests)
			gotest.JSONEq(it, `{"passed":1,"failed":0,"skipped":0}`, string(doc.Runs[0].Result.Behaviors))
			gotest.JSONEq(it, `{"passed":2,"failed":1,"skipped":0}`, string(doc.Runs[1].Result.Behaviors))
			gotest.Contains(it, run.Stdout, `"result":{"exitCode":0,"packages":`)
		})
		w.It("names the directory the records are kept in, which holds a file for each", func(it *gotest.T) {
			gotest.Regexp(it, `^\{"version":"[^"]*","historyDir":`, run.Stdout)
			gotest.True(it, filepath.IsAbs(doc.HistoryDir), "historyDir: %q", doc.HistoryDir)
			gotest.Len(it, doc.Runs, 2)
			gotest.Equal(it, tr.history(it), []string{
				filepath.Join(doc.HistoryDir, doc.Runs[1].ID+".json"),
				filepath.Join(doc.HistoryDir, doc.Runs[0].ID+".json"),
			})
		})
		w.It("the text format prints one line for each, newest first", func(it *gotest.T) {
			gotest.Equal(it, 0, text.Exit, "stderr: %s", text.Stderr)
			lines := strings.Split(strings.TrimRight(text.Stdout, "\n"), "\n")
			gotest.Len(it, lines, 2)
			gotest.Regexp(it, `\| PASS exit 0 \| packages: 1 current, 0 stale, 0 unknown \| .*gotest \./b/$`, lines[0])
			gotest.Regexp(it, `\| FAIL exit 1 \| packages: 1 current, 1 stale, 0 unknown \| .*gotest \./c/ \./d/$`, lines[1])
		})
	})
}

func (s *CLIRunRecordsTestSuite) TestNothingRecorded(t *gotest.T) {
	tr := stageFresh(t)
	run := tr.run(t, "runs")

	t.When("gotest runs is given in a working directory without a record", func(w *gotest.T) {
		w.It("says no run is recorded and exits 0", func(it *gotest.T) {
			gotest.Equal(it, 0, run.Exit, "stderr: %s", run.Stderr)
			gotest.Equal(it, "no run of "+tr.dir+" is recorded\n", run.Stdout)
			gotest.Empty(it, run.Stderr)
		})
	})
}

func (s *CLIRunRecordsTestSuite) TestAStreamNoLongerKept(t *gotest.T) {
	tr := stageFresh(t)
	events := filepath.Join(t.TempDir(), "events.json")
	gotest.Equal(t, 0, tr.run(t, "-json", "--events-file="+events, "./b/").Exit)
	gotest.Equal(t, 0, tr.run(t, "-json", "./b/").Exit)
	files := tr.history(t)
	gotest.Len(t, files, 2)
	kept := readKept(t, files[1]).EventsFile
	gotest.True(t, keptBeside(files[1], kept), "events file: %q", kept)
	gotest.NoError(t, os.Remove(kept))
	gotest.NoError(t, os.Remove(events))
	doc, _ := tr.runs(t)

	t.When("gotest runs lists a run whose kept stream was removed, beside a run whose --events-file was removed", func(w *gotest.T) {
		w.It("lists the first without an events file and the second with its file", func(it *gotest.T) {
			gotest.Len(it, doc.Runs, 2)
			gotest.Empty(it, doc.Runs[0].EventsFile)
			gotest.Equal(it, events, doc.Runs[1].EventsFile)
		})
	})
}

func (s *CLIRunRecordsTestSuite) TestAGzipCompressedStream(t *gotest.T) {
	tr, local := stageFresh(t), stageFresh(t)
	gotest.Equal(t, 1, tr.run(t, "-json", "./b/", "./d/").Exit)
	kept := readKept(t, tr.history(t)[0]).EventsFile
	plain := filepath.Join(t.TempDir(), "events.json")
	gotest.NoError(t, os.WriteFile(plain, []byte(gunzipFile(t, kept)), 0o600))
	readers := [][]string{
		{"summary", "--format=json"},
		{"spec", "--format=json"},
		{"summary", "--format=intoto-test-result"},
	}
	type read struct{ kept, plain testkit.Run }
	var reads []read
	for _, args := range readers {
		reads = append(reads, read{
			tr.run(t, append(slices.Clone(args), "--input="+kept)...),
			tr.run(t, append(slices.Clone(args), "--input="+plain)...),
		})
	}
	imported := local.run(t, "runs", "--import="+kept)
	doc, _ := local.runs(t)

	t.When("a run's kept stream is read back", func(w *gotest.T) {
		w.It("summary --input, spec --input and summary --format=intoto-test-result render it as they render it decompressed", func(it *gotest.T) {
			gotest.Len(it, reads, len(readers))
			for i := range reads {
				r := &reads[i]
				gotest.Equal(it, r.plain.Exit, r.kept.Exit, "%v: %s", readers[i], r.kept.Stderr)
				gotest.Equal(it, r.plain.Stdout, r.kept.Stdout, "%v", readers[i])
				gotest.Contains(it, r.kept.Stdout, "TestFails")
			}
		})
		w.It("runs --import keeps it as the run", func(it *gotest.T) {
			gotest.Equal(it, 0, imported.Exit, "stderr: %s", imported.Stderr)
			gotest.Len(it, doc.Runs, 1)
			gotest.Equal(it, kept, doc.Runs[0].EventsFile)
			gotest.Equal(it, 1, doc.Runs[0].Result.ExitCode)
			gotest.Equal(it, []ranPackage{{"fresh/b", "pass", ""}, {"fresh/d", "fail", ""}}, withoutHashes(doc.Runs[0].Ran))
		})
	})
}

// withoutHashes is ran with its input hashes left out.
func withoutHashes(ran []ranPackage) []ranPackage {
	out := slices.Clone(ran)
	for i := range out {
		out[i].InputHash = ""
	}
	return out
}

func (s *CLIRunRecordsTestSuite) TestARunThatRanNothing(t *gotest.T) {
	tr := stageRecords(t)
	gotest.Equal(t, 0, tr.run(t, "./good/").Exit)
	gotest.Equal(t, 0, tr.run(t, "--changed", "./good/").Exit)
	text := tr.run(t, "runs")

	t.When("gotest runs follows a --changed run that left every package out", func(w *gotest.T) {
		w.It("the text format prints EMPTY exit 0 for it and PASS exit 0 for the run before it", func(it *gotest.T) {
			lines := strings.Split(strings.TrimRight(text.Stdout, "\n"), "\n")
			gotest.Len(it, lines, 2)
			gotest.Regexp(it, `\| EMPTY exit 0 \| packages: 0 current, 0 stale, 0 unknown \| .*gotest --changed \./good/$`, lines[0])
			gotest.Regexp(it, `\| PASS exit 0 \| packages: 1 current, 0 stale, 0 unknown \| .*gotest \./good/$`, lines[1])
		})
	})
}

// A record of a -json run all of whose tests were skipped, as gotest wrote
// one before it counted behaviors.
const recordWithoutBehaviors = `{"Manifest":{"Version":"v1.42.0","Args":["-json","./b/"]},"Result":{"ExitCode":0,"Packages":{"Passed":1,"Failed":0,"Skipped":0},"Tests":{"Passed":0,"Failed":0,"Skipped":2}},"Failed":[]}`

func (s *CLIRunRecordsTestSuite) TestARecordWithoutBehaviors(t *gotest.T) {
	tr := stageFresh(t)
	gotest.Equal(t, 0, tr.run(t, "./b/").Exit)
	doc, _ := tr.runs(t)
	name := time.Now().UTC().Add(time.Minute).Format("20060102T150405.000000000Z") + "-1-00000000.json"
	gotest.NoError(t, os.WriteFile(filepath.Join(doc.HistoryDir, name), []byte(recordWithoutBehaviors+"\n"), 0o600))
	text := tr.run(t, "runs")

	t.When("gotest runs lists a record that counts tests and no behaviors, as gotest before v1.43 wrote one, all its tests skipped", func(w *gotest.T) {
		w.It("the text format prints EMPTY exit 0 for it", func(it *gotest.T) {
			gotest.Equal(it, 0, text.Exit, "stderr: %s", text.Stderr)
			lines := strings.Split(strings.TrimRight(text.Stdout, "\n"), "\n")
			gotest.Len(it, lines, 2)
			gotest.Regexp(it, `\| EMPTY exit 0 \| .*gotest -json \./b/$`, lines[0])
			gotest.Regexp(it, `\| PASS exit 0 \| .*gotest \./b/$`, lines[1])
		})
	})
}

func (s *CLIRunRecordsTestSuite) TestImportingAStream(t *gotest.T) {
	ci, local := stageFresh(t), stageFresh(t)
	saved, _ := ci.stream(t, "./b/", "./c/")
	imported := local.run(t, "runs", "--import="+saved)
	doc, _ := local.runs(t)
	empty := filepath.Join(t.TempDir(), "empty.json")
	gotest.NoError(t, os.WriteFile(empty, []byte(`{"Action":"output","Package":"fresh/b","Output":"x\n"}`+"\n"), 0o600))
	refused := local.run(t, "runs", "--import="+empty)

	t.When("gotest runs --import names a saved stream of a run", func(w *gotest.T) {
		w.It("lists it among the records as imported, with its packages and the file's path", func(it *gotest.T) {
			gotest.Equal(it, 0, imported.Exit, "stderr: %s", imported.Stderr)
			gotest.Len(it, doc.Runs, 1)
			gotest.True(it, doc.Runs[0].Imported)
			gotest.Equal(it, saved, doc.Runs[0].EventsFile)
			gotest.Equal(it, 2, doc.Runs[0].Packages.Total)
		})
		w.It("refuses with exit 2 a file that holds no package verdict", func(it *gotest.T) {
			gotest.Equal(it, 2, refused.Exit, "stdout: %s", refused.Stdout)
			gotest.Contains(it, refused.Stderr, "the stream holds no package's verdict")
		})
	})
}
