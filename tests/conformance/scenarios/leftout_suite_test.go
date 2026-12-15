package scenarios_test

import (
	"os"
	"strings"
	"time"

	"github.com/mvrahden/go-test/internal/testkit"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// ScenariosLeftOutTestSuite: an unbound scenario names the test a build
// constraint leaves out of the build.
type ScenariosLeftOutTestSuite struct {
	dir                         string
	plain, text, tagged         testkit.Run
	onUnbound, verify           testkit.Run
	doc, taggedDoc, verifiedDoc document
}

const (
	appSpec     = "specs/app/spec.md"
	clusterSpec = "specs/cluster/spec.md"
)

func (s *ScenariosLeftOutTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true, Timeout: 30 * time.Second, SetupTimeout: 120 * time.Second}
}

func (s *ScenariosLeftOutTestSuite) BeforeAll(t *gotest.T) {
	s.dir = tempDir(t, "gotest-scenarios-leftout-")
	mod := stageOf(t, "scenariosleftout", s.dir, "mod")
	s.plain = scenarios(t, mod, "--format=json")
	s.doc = readDoc(t, &s.plain)
	s.text = scenarios(t, mod)
	s.tagged = scenarios(t, mod, "--format=json", "-tags=rehearsal", "./app")
	s.taggedDoc = readDoc(t, &s.tagged)
	s.onUnbound = scenarios(t, mod, "--specs=specs/cluster", "--fail-on=unbound")
	s.verify = scenarios(t, mod, "--verify", "--format=json")
	s.verifiedDoc = readDoc(t, &s.verify)
}

func (s *ScenariosLeftOutTestSuite) AfterAll(t *gotest.T) {
	if s.dir != "" {
		gotest.NoError(t, os.RemoveAll(s.dir))
	}
}

func (s *ScenariosLeftOutTestSuite) TestTestsThisBuildLeavesOut(t *gotest.T) {
	t.When("a scenario's only test sits behind a build tag the build lacks", func(w *gotest.T) {
		w.It("lists the scenario as unbound, naming the test's file and line and the tag", func(it *gotest.T) {
			sc := byTitle(it, &s.doc, appSpec, "A failover")
			gotest.Equal(it, "unbound", sc.Status)
			gotest.Empty(it, sc.Whens)
			gotest.Equal(it, []string{"app/failover_suite_test.go:10, behind rehearsal"}, sc.leftOut())
			gotest.Equal(it, []need{{"tag", "rehearsal", "behind rehearsal"}}, sc.LeftOut[0].Needs)
			gotest.Contains(it, s.text.Stdout, "Rehearsals / A failover\n             not in this build, behind rehearsal: app/failover_suite_test.go:10 states it\n")
		})
		w.It("names them too when the package holds no other file", func(it *gotest.T) {
			sc := byTitle(it, &s.doc, clusterSpec, "A drain")
			gotest.Equal(it, []string{"cluster/cluster_suite_test.go:10, behind rehearsal"}, sc.leftOut())
		})
		w.It("counts it as left out of this build in the summary and the closing line", func(it *gotest.T) {
			gotest.Equal(it, 3, s.doc.Summary.LeftOut)
			gotest.Equal(it, map[string]int{"bound": 2, "unbound": 5}, s.doc.Summary.Statuses)
			lines := strings.Split(strings.TrimSuffix(s.text.Stdout, "\n"), "\n")
			gotest.Equal(it, "gotest scenarios: PASS exit 0 | scenarios: 7 (2 bound, 5 unbound) | left out of this build: 3 | evidence: none", lines[len(lines)-1])
		})
		w.It("exits 1 under --fail-on=unbound, as for any unbound scenario", func(it *gotest.T) {
			gotest.Equal(it, 1, s.onUnbound.Exit, "stderr: %s", s.onUnbound.Stderr)
			gotest.Contains(it, s.onUnbound.Stdout, "scenarios: 1 (1 unbound) | left out of this build: 1 |")
		})
	})

	t.When("a scenario's only test is in a file for builds without a tag, and the build has it", func(w *gotest.T) {
		w.It("names the file and the tag as one that has to be off", func(it *gotest.T) {
			sc := byTitle(it, &s.taggedDoc, appSpec, "A dry run")
			gotest.Equal(it, "unbound", sc.Status)
			gotest.Equal(it, []string{"app/dry_suite_test.go:10, needs rehearsal off"}, sc.leftOut())
		})
	})

	t.When("a scenario's only test is behind a build tag and for another platform", func(w *gotest.T) {
		w.It("names the file, the tag and the platform", func(it *gotest.T) {
			sc := byTitle(it, &s.doc, appSpec, "Another platform")
			gotest.Equal(it, []string{"app/netbsd_suite_test.go:10, behind rehearsal, netbsd only"}, sc.leftOut())
		})
	})

	t.When("a behavior of the build and one in a left-out file state the same scenario", func(w *gotest.T) {
		w.It("lists the scenario as bound, naming the build's behavior alone", func(it *gotest.T) {
			sc := byTitle(it, &s.doc, appSpec, "A start")
			gotest.Equal(it, "bound", sc.Status)
			gotest.Equal(it, []string{"app/app_suite_test.go:9"}, at(sc.Clauses[0].Its))
			gotest.Empty(it, sc.LeftOut)
		})
	})

	t.When("a left-out file does not compile under the settings it needs", func(w *gotest.T) {
		w.It("names the file, what the build lacks and the error, and exits 0", func(it *gotest.T) {
			gotest.Equal(it, 0, s.plain.Exit, "stderr: %s", s.plain.Stderr)
			gotest.Len(it, s.doc.LeftOutUnread, 1)
			torn := s.doc.LeftOutUnread[0]
			gotest.Equal(it, "torn/torn_suite_test.go", torn.File)
			gotest.Equal(it, []need{{"tag", "torn", "behind torn"}}, torn.Needs)
			gotest.Contains(it, torn.Why, "undefined: missing")
			gotest.Empty(it, byTitle(it, &s.doc, appSpec, "A torn file").LeftOut)
			gotest.Empty(it, s.doc.Unreadable)
		})
	})

	t.When("scenarios is given --verify in a module with a left-out test", func(w *gotest.T) {
		w.It("runs nothing of the left-out file and still names it", func(it *gotest.T) {
			gotest.Equal(it, 0, s.verify.Exit, "stderr: %s", s.verify.Stderr)
			gotest.Equal(it, []string{"leftmod/app"}, s.verifiedDoc.Run.Packages)
			gotest.Equal(it, "verified", byTitle(it, &s.verifiedDoc, appSpec, "A start").Status)
			sc := byTitle(it, &s.verifiedDoc, clusterSpec, "A drain")
			gotest.Equal(it, "unbound", sc.Status)
			gotest.Equal(it, []string{"cluster/cluster_suite_test.go:10, behind rehearsal"}, sc.leftOut())
		})
	})
}
