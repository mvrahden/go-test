package envread_test

import (
	"os"

	"github.com/mvrahden/go-test/pkg/gotest"
)

type EnvReadTestSuite struct{}

func (s *EnvReadTestSuite) TestReadsAVariable(t *gotest.T) {
	gotest.NotEqual(t, "bad", os.Getenv("INPUTS_PROBE"))
}
