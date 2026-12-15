package settings

import (
	"strings"

	"github.com/mvrahden/go-test/pkg/gotest"
)

type SettingsTestSuite struct{}

func (s *SettingsTestSuite) TestParse(t *gotest.T) {
	t.When("the value contains an equals sign", func(w *gotest.T) {
		key, value, _ := strings.Cut("query=a=b", "=")

		w.It("reads the key", func(it *gotest.T) {
			gotest.Equal(it, "query", key)
		})
		w.It("keeps the complete value", func(it *gotest.T) {
			gotest.Equal(it, "a=b", value)
		})
	})
}
