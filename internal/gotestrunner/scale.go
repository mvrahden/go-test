package gotestrunner

import (
	"os"
	"strconv"
	"sync"
	"time"
)

// envTimeoutScale multiplies every budget a run holds a suite or fixture to.
const envTimeoutScale = "GOTEST_TIMEOUT_SCALE"

// timeoutScale reads envTimeoutScale once and leaves it set: the suite and
// fixture processes the runner starts read it too. A value that is no number
// above zero counts as 1 here; those processes fail every suite naming it.
var timeoutScale = sync.OnceValue(readTimeoutScale)

func readTimeoutScale() float64 {
	f, err := strconv.ParseFloat(os.Getenv(envTimeoutScale), 64)
	if err != nil || !(f > 0) || f > 1e6 {
		return 1
	}
	return f
}

// scaled is d multiplied by GOTEST_TIMEOUT_SCALE, as the fixture and suite
// processes scale their budgets. Zero and negative durations stay as they are.
func scaled(d time.Duration) time.Duration {
	f := timeoutScale()
	if d <= 0 || f == 1 {
		return d
	}
	return time.Duration(float64(d) * f)
}
