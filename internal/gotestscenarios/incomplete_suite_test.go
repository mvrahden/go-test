package gotestscenarios_test

import (
	"bytes"

	"github.com/mvrahden/go-test/internal/gotestscenarios"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// ScenariosIncompleteNoteTestSuite: the text report's note on methods whose
// behaviors only a run can name.
type ScenariosIncompleteNoteTestSuite struct{}

func (s *ScenariosIncompleteNoteTestSuite) SuiteConfig() gotest.SuiteConfig {
	return gotest.SuiteConfig{Parallel: true}
}

func (s *ScenariosIncompleteNoteTestSuite) TestTheNoteCountsMethods(t *gotest.T) {
	notes := []string{
		"CartTestSuite.TestRows: shop/cart_suite_test.go:12:3: Each over entries that are not a literal table",
		"CartTestSuite.TestRows: shop/cart_suite_test.go:19:4: It description is not a string literal",
		"CartTestSuite.TestRows: stock/cart_suite_test.go:7:3: It description is not a string literal",
		"CartTestSuite.TestOther: shop/cart_suite_test.go:30:3: It description is not a string literal",
	}
	text := func(notes []string, unbound int) string {
		var out bytes.Buffer
		doc := gotestscenarios.Bind(nil, nil, &gotestscenarios.Options{Incomplete: notes})
		doc.Summary.Statuses[gotestscenarios.StatusUnbound] = unbound
		gotestscenarios.RenderText(&out, &doc, gotestscenarios.Verdict{})
		return out.String()
	}

	t.When("a method has several places the source cannot read", func(w *gotest.T) {
		w.It("counts it once, and a suite of the same name in another file apart", func(it *gotest.T) {
			gotest.Equal(it, 3, gotestscenarios.IncompleteMethods(notes))
			gotest.Contains(it, text(notes, 2), "incomplete 3 test methods name behaviors only while running, where reading the source cannot find them; a scenario tested there reads as unbound (--format=json lists them)\n")
		})
	})
	t.When("one method is named", func(w *gotest.T) {
		w.It("says so in the singular", func(it *gotest.T) {
			gotest.Contains(it, text(notes[:2], 1), "incomplete 1 test method names behaviors only while running,")
		})
	})
	t.When("no scenario is unbound", func(w *gotest.T) {
		w.It("leaves the note out: it has nothing to explain", func(it *gotest.T) {
			gotest.NotContains(it, text(notes, 0), "incomplete")
		})
	})
	t.When("every unbound scenario is stated in a file left out of this build", func(w *gotest.T) {
		w.It("leaves the note out: those have their reason", func(it *gotest.T) {
			doc := gotestscenarios.Bind(nil, nil, &gotestscenarios.Options{Incomplete: notes})
			doc.Summary.Statuses[gotestscenarios.StatusUnbound], doc.Summary.LeftOut = 2, 2
			gotest.False(it, doc.Unexplained())
			doc.Summary.LeftOut = 1
			gotest.True(it, doc.Unexplained())
		})
	})
}
