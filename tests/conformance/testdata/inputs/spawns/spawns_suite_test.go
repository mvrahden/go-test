package spawns_test

import (
	"os/exec"

	"github.com/mvrahden/go-test/pkg/gotest"
)

type SpawnsTestSuite struct{}

func (s *SpawnsTestSuite) TestStartsAProgram(t *gotest.T) {
	out, err := exec.Command("go", "env", "GOOS").Output()
	gotest.NoError(t, err)
	gotest.NotEmpty(t, out)
}
