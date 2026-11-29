package withredundant //nolint:stdlib-test // stdlib tests are this fixture's input

import (
	"errors"
	"testing"

	"github.com/mvrahden/go-test/pkg/gotest"
)

// === Tier 1: Error before ErrorIs/ErrorContains/ErrorAs ===

func TestErrorBeforeErrorIs(t *testing.T) {
	err := errors.New("x")
	target := errors.New("target")
	gotest.Error(t, err) // want `Error is redundant before ErrorIs`
	gotest.ErrorIs(t, err, target)
}

func TestErrorBeforeErrorContains(t *testing.T) {
	err := errors.New("x")
	gotest.Error(t, err) // want `Error is redundant before ErrorContains`
	gotest.ErrorContains(t, err, "msg")
}

func TestErrorBeforeErrorAs(t *testing.T) {
	err := errors.New("x")
	gotest.Error(t, err) // want `Error is redundant before ErrorAs`
	gotest.ErrorAs(t, err)
}

func TestErrorBeforeErrorIsWithMsg(t *testing.T) {
	err := errors.New("x")
	target := errors.New("target")
	gotest.Error(t, err, "guard") // want `Error is redundant before ErrorIs`
	gotest.ErrorIs(t, err, target)
}

// === Tier 2: NotNil before NotEmpty/Len/Contains ===

func TestNotNilBeforeNotEmpty(t *testing.T) {
	var s []int
	gotest.NotNil(t, s) // want `NotNil is redundant before NotEmpty`
	gotest.NotEmpty(t, s)
}

func TestNotNilBeforeLenPositive(t *testing.T) {
	var s []int
	gotest.NotNil(t, s) // want `NotNil is redundant before Len`
	gotest.Len(t, s, 3)
}

func TestNotNilBeforeContains(t *testing.T) {
	s := []int{1, 2, 3}
	gotest.NotNil(t, s) // want `NotNil is redundant before Contains`
	gotest.Contains(t, s, 1)
}

// === Tier 2: NotEmpty before Len/Contains ===

func TestNotEmptyBeforeLenPositive(t *testing.T) {
	var s []int
	gotest.NotEmpty(t, s) // want `NotEmpty is redundant before Len`
	gotest.Len(t, s, 3)
}

func TestNotEmptyBeforeContains(t *testing.T) {
	s := []int{1, 2, 3}
	gotest.NotEmpty(t, s) // want `NotEmpty is redundant before Contains`
	gotest.Contains(t, s, 1)
}

// === Negative cases: should NOT produce diagnostics ===

func TestNotNilBeforeLenZero(t *testing.T) {
	var s []int
	gotest.NotNil(t, s)
	gotest.Len(t, s, 0) //nolint:assertion-simplify // testing that NotNil+Len(0) is not redundant
}

func TestNotEmptyBeforeLenZeroInAnyBase(t *testing.T) {
	var s []int
	gotest.NotEmpty(t, s)
	gotest.Len(t, s, 0x0)
	gotest.NotEmpty(t, s)
	gotest.Len(t, s, 0X0)
	gotest.NotEmpty(t, s)
	gotest.Len(t, s, 0b0)
	gotest.NotEmpty(t, s)
	gotest.Len(t, s, 0B0)
	gotest.NotEmpty(t, s)
	gotest.Len(t, s, 0o0)
	gotest.NotEmpty(t, s)
	gotest.Len(t, s, 0O0)
	gotest.NotEmpty(t, s)
	gotest.Len(t, s, 00)
	gotest.NotEmpty(t, s)
	gotest.Len(t, s, 0_0)
	gotest.NotEmpty(t, s)
	gotest.Len(t, s, 0x_0)
	gotest.NotEmpty(t, s)
	gotest.Len(t, s, 000)
	gotest.NotEmpty(t, s)
	gotest.Len(t, s, 0x00)
}

func TestNotNilBeforeLenZeroInAnyBase(t *testing.T) {
	var s []int
	gotest.NotNil(t, s)
	gotest.Len(t, s, 0x0)
	gotest.NotNil(t, s)
	gotest.Len(t, s, 00)
}

func TestNotEmptyBeforeLenHex(t *testing.T) {
	var s []int
	gotest.NotEmpty(t, s) // want `NotEmpty is redundant before Len`
	gotest.Len(t, s, 0x3)
}

func TestNotEmptyBeforeLenOctal(t *testing.T) {
	var s []int
	gotest.NotEmpty(t, s) // want `NotEmpty is redundant before Len`
	gotest.Len(t, s, 03)
}

func TestNotNilBeforeLenBinary(t *testing.T) {
	var s []int
	gotest.NotNil(t, s) // want `NotNil is redundant before Len`
	gotest.Len(t, s, 0b11)
}

func TestDifferentVariables(t *testing.T) {
	err1 := errors.New("x")
	err2 := errors.New("y")
	gotest.Error(t, err1)
	gotest.ErrorIs(t, err2, errors.New("z"))
}

func TestNonAdjacentStatements(t *testing.T) {
	err := errors.New("x")
	gotest.Error(t, err)
	_ = err.Error()
	gotest.ErrorIs(t, err, errors.New("z"))
}

func TestStandaloneAssertions(t *testing.T) {
	err := errors.New("x")
	gotest.ErrorIs(t, err, errors.New("target"))
	gotest.ErrorContains(t, err, "msg")

	s := []int{1, 2, 3}
	gotest.NotEmpty(t, s)
}

// === The fix keeps the removed assertion's message and comments ===

func TestRedundantKeepsMessage(t *testing.T) {
	err := errors.New("x")
	gotest.Error(t, err, "loading %s", "config") // want `Error is redundant before ErrorContains`
	gotest.ErrorContains(t, err,
		"msg",
	)
}

func TestRedundantKeepsComments(t *testing.T) {
	var s []int
	gotest.NotNil(t, s /* built above */) // want `NotNil is redundant before NotEmpty`
	gotest.NotEmpty(t, s)
}

func TestRedundantBothMessages(t *testing.T) {
	err := errors.New("x")
	gotest.Error(t, err, "guard") // want `Error is redundant before ErrorContains`
	gotest.ErrorContains(t, err, "msg", "contains")
}

// === Operands each assertion evaluates anew are no repeat ===

var errSentinel = errors.New("sentinel")

func load() error { return errSentinel }

func TestCallOperand(t *testing.T) {
	gotest.Error(t, load())
	gotest.ErrorIs(t, load(), errSentinel)
}

func TestReceiveOperand(t *testing.T) {
	ch := make(chan []int, 2)
	gotest.NotEmpty(t, <-ch)
	gotest.Len(t, <-ch, 3)
}

func TestConversionOperand(t *testing.T) {
	s := "abc"
	gotest.NotNil(t, []byte(s))
	gotest.NotEmpty(t, []byte(s))
}

// === a pair split between an Each row's T and another T stays: removing
// either one changes what halts ===

type RowPairsTestSuite struct{}

func (s *RowPairsTestSuite) TestRowPairs(t *gotest.T) {
	for row, err := range gotest.Each(t, []error{nil}) {
		gotest.Error(t, err)
		gotest.ErrorContains(row, err, "boom")
		gotest.Error(row, err)
		gotest.ErrorContains(t, err, "boom")
		gotest.Error(row, err) // want `Error is redundant before ErrorContains`
		gotest.ErrorContains(row, err, "boom")
		gotest.Error(t, err) // want `Error is redundant before ErrorContains`
		gotest.ErrorContains(t, err, "boom")
	}
}
