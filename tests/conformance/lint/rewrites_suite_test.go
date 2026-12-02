package lint_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mvrahden/go-test/internal/testkit"
	"github.com/mvrahden/go-test/pkg/gotest"
)

// LinterRewritesTestSuite: an assertion lint offers to rewrite keeps its
// verdict once rewritten; where the operand's type would change it, lint
// offers no fix.
type LinterRewritesTestSuite struct {
	dir string
	// per row, by package name
	findings map[string][]string
	before   map[string]string
	after    map[string]string
	// what go test said of a row after the fix: its output, and how the run
	// ended, for a row left without a verdict
	afterOut map[string]string
	fixErr   map[string]string
	fixed    map[string]string
}

func (s *LinterRewritesTestSuite) SuiteConfig() gotest.SuiteConfig {
	// BeforeAll runs go test twice over every row, and lint -fix and go vet
	// once over all of them: 20s on a developer machine. The budget is the one
	// a fix per row needed on a Windows runner, until that runner has measured
	// this.
	return gotest.SuiteConfig{Parallel: true, Timeout: 30 * time.Second, SetupTimeout: 5 * time.Minute}
}

// rewriteRow is one operand type under one assertion, staged as a package of
// its own with a single test.
type rewriteRow struct {
	Desc    string
	group   string
	imports []string
	decls   string
	body    string
	// rules are the lint categories the assertion is reported under.
	rules []string
	// want is the assertion line after lint -fix; empty when no fix applies.
	want string
	// gone is an assertion line lint -fix removes.
	gone string
	// verdict is the test's verdict before the fix, and after it.
	verdict string
}

const (
	groupConcrete       = "concrete"
	groupInterface      = "interface"
	groupCore           = "core"
	groupBool           = "bool"
	groupErrorMsg       = "errormsg"
	groupOrdering       = "ordering"
	groupLen            = "len"
	groupEquality       = "equality"
	groupTypeArgs       = "typeargs"
	groupErrorsIs       = "errorsis"
	groupGuards         = "guards"
	groupRedundant      = "redundant"
	groupRedundantIface = "redundantiface"
	groupRedundantZero  = "redundantzero"
	groupImpure         = "impure"
)

const (
	simplify  = "assertion-simplify"
	typeGuard = "assertion-type-guard"
	redundant = "assertion-redundant"
)

const myErr = "type myErr struct{}\n\nfunc (*myErr) Error() string { return \"boom\" }\n"

var rewriteRows = []rewriteRow{
	// A typed nil pointer is not a nil error once converted to one.
	{Desc: "True of a nil *myErr == nil", group: groupConcrete, decls: myErr,
		body: "var p *myErr\n\tgotest.True(t, p == nil)", rules: []string{simplify}, want: "gotest.Zero(t, p)", verdict: "pass"},
	{Desc: "Equal of nil and a nil *myErr", group: groupConcrete, decls: myErr,
		body: "var p *myErr\n\tgotest.Equal(t, nil, p)", rules: []string{simplify}, want: "gotest.Zero(t, p)", verdict: "pass"},
	{Desc: "Nil of a nil *myErr", group: groupConcrete, decls: myErr,
		body: "var p *myErr\n\tgotest.Nil(t, p)", rules: []string{simplify}, want: "gotest.Zero(t, p)", verdict: "pass"},
	{Desc: "Zero of a nil *myErr", group: groupConcrete, decls: myErr,
		body: "var p *myErr\n\tgotest.Zero(t, p)", verdict: "pass"},
	{Desc: "Empty of a nil *myErr", group: groupConcrete, decls: myErr,
		body: "var p *myErr\n\tgotest.Empty(t, p)", verdict: "pass"},
	{Desc: "Nil of a type parameter constrained by error", group: groupConcrete, decls: myErr + "\nfunc check[E error](t *testing.T, e E) {\n\tgotest.Nil(t, e)\n}\n",
		body: "check[*myErr](t, nil)", verdict: "pass"},
	{Desc: "True of a nil error == nil", group: groupConcrete,
		body: "var err error\n\tgotest.True(t, err == nil)", rules: []string{simplify}, want: "gotest.NoError(t, err)", verdict: "pass"},
	{Desc: "Zero of an error holding a nil *myErr", group: groupConcrete, decls: myErr,
		body: "var err error = (*myErr)(nil)\n\tgotest.Zero(t, err)", rules: []string{simplify}, want: "gotest.NoError(t, err)", verdict: "fail"},

	// Nil looks through an interface; Zero and NoError do not.
	{Desc: "Nil of an error holding a nil *myErr", group: groupInterface, decls: myErr,
		body: "var err error = (*myErr)(nil)\n\tgotest.Nil(t, err)", rules: []string{simplify}, verdict: "pass"},
	{Desc: "NotNil of an error holding a nil *myErr", group: groupInterface, decls: myErr,
		body: "var err error = (*myErr)(nil)\n\tgotest.NotNil(t, err)", rules: []string{simplify}, verdict: "fail"},
	{Desc: "Nil of an any holding a nil *int", group: groupInterface,
		body: "var v any = (*int)(nil)\n\tgotest.Nil(t, v)", rules: []string{simplify}, verdict: "pass"},
	{Desc: "Empty of an error holding a nil *myErr", group: groupInterface, decls: myErr,
		body: "var err error = (*myErr)(nil)\n\tgotest.Empty(t, err)", rules: []string{simplify}, verdict: "pass"},
	{Desc: "True of an any holding a nil *int == nil", group: groupInterface,
		body: "var v any = (*int)(nil)\n\tgotest.True(t, v == nil)", rules: []string{simplify}, want: "gotest.Zero(t, v)", verdict: "fail"},

	// A type parameter reads as its core type; unsafe.Pointer is nilable.
	{Desc: "Nil of a type parameter over *int", group: groupCore, decls: "func check[P ~*int](t *testing.T, p P) {\n\tgotest.Nil(t, p)\n}\n",
		body: "check[*int](t, nil)", rules: []string{simplify}, want: "gotest.Zero(t, p)", verdict: "pass"},
	{Desc: "True of a type parameter over []int == nil", group: groupCore, decls: "func check[P ~[]int](t *testing.T, p P) {\n\tgotest.True(t, p == nil)\n}\n",
		body: "check[[]int](t, nil)", rules: []string{simplify}, want: "gotest.Nil(t, p)", verdict: "pass"},
	{Desc: "Empty of a type parameter over []E", group: groupCore, decls: "func check[S ~[]E, E any](t *testing.T, s S) {\n\tgotest.Empty(t, s)\n}\n",
		body: "check[[]int](t, nil)", verdict: "pass"},
	{Desc: "Nil of an unsafe.Pointer", group: groupCore, imports: []string{"unsafe"},
		body: "var up unsafe.Pointer\n\tgotest.Nil(t, up)", rules: []string{simplify}, want: "gotest.Zero(t, up)", verdict: "pass"},

	// True takes a bool, nothing else.
	{Desc: "Equal of true and a bool", group: groupBool,
		body: "b := true\n\tgotest.Equal(t, true, b)", rules: []string{simplify}, want: "gotest.True(t, b)", verdict: "pass"},
	{Desc: "Equal of true and a named bool", group: groupBool, decls: "type flag bool\n",
		body: "var f flag = true\n\tgotest.Equal(t, true, f)", verdict: "pass"},
	{Desc: "Equal of true and an any holding a bool", group: groupBool,
		body: "var v any = true\n\tgotest.Equal(t, true, v)", verdict: "pass"},

	// ErrorContains takes an error.
	{Desc: "Contains of an error's message", group: groupErrorMsg, imports: []string{"errors"},
		body: "err := errors.New(\"boom\")\n\tgotest.Contains(t, err.Error(), \"oo\")", rules: []string{simplify}, want: "gotest.ErrorContains(t, err, \"oo\")", verdict: "pass"},
	{Desc: "Contains of a message from a value that does not implement error", group: groupErrorMsg, decls: myErr,
		body: "var v myErr\n\tgotest.Contains(t, v.Error(), \"oo\")", verdict: "pass"},

	// cmp.Compare orders NaN below every number; the operators do not.
	{Desc: "False of an int >", group: groupOrdering,
		body: "i, j := 1, 2\n\tgotest.False(t, i > j)", rules: []string{simplify}, want: "gotest.LessOrEqual(t, i, j)", verdict: "pass"},
	{Desc: "False of a float > NaN", group: groupOrdering, imports: []string{"math"},
		body: "x, y := 1.0, math.NaN()\n\tgotest.False(t, x > y)", verdict: "pass"},
	{Desc: "True of NaN < a float", group: groupOrdering, imports: []string{"math"},
		body: "x, y := math.NaN(), 1.0\n\tgotest.True(t, x < y)", verdict: "fail"},

	// len of a pointer to an array is its array's length, nil or not; Len and
	// Empty follow no pointer to an array and Empty follows every pointer.
	{Desc: "True of len of a *[3]int == 3", group: groupLen,
		body: "p := &[3]int{}\n\tgotest.True(t, len(p) == 3)", rules: []string{simplify}, want: "gotest.Equal(t, len(p), 3)", verdict: "pass"},
	{Desc: "True of len of a nil *[3]int > 0", group: groupLen,
		body: "var p *[3]int\n\tgotest.True(t, len(p) > 0)", rules: []string{simplify}, want: "gotest.Greater(t, len(p), 0)", verdict: "pass"},
	{Desc: "Equal of 0 and len of a nil *[3]int", group: groupLen,
		body: "var p *[3]int\n\tgotest.Equal(t, 0, len(p))", verdict: "fail"},
	{Desc: "Greater of len of a nil *[3]int and 0", group: groupLen,
		body: "var p *[3]int\n\tgotest.Greater(t, len(p), 0)", verdict: "pass"},
	{Desc: "Len of a pointer to an empty slice and 0", group: groupLen,
		body: "s := []int{}\n\tgotest.Len(t, &s, 0)", verdict: "fail"},
	{Desc: "Len of a nil any and 0", group: groupLen,
		body: "var v any\n\tgotest.Len(t, v, 0)", verdict: "fail"},
	{Desc: "True of len of a slice == 3", group: groupLen,
		body: "s := []int{1, 2, 3}\n\tgotest.True(t, len(s) == 3)", rules: []string{simplify}, want: "gotest.Len(t, s, 3)", verdict: "pass"},
	{Desc: "Empty of an any holding an empty slice", group: groupLen,
		body: "var v any = []int{}\n\tgotest.Empty(t, v)", verdict: "pass"},
	{Desc: "Len of a nil slice and 0", group: groupLen,
		body: "var s []int\n\tgotest.Len(t, s, 0)", rules: []string{simplify}, want: "gotest.Empty(t, s)", verdict: "pass"},

	// == is identity on pointers; Equal is structure.
	{Desc: "True of two distinct pointers ==", group: groupEquality,
		body: "a, b := new(int), new(int)\n\tgotest.True(t, a == b)", rules: []string{simplify}, want: "gotest.Same(t, a, b)", verdict: "fail"},
	{Desc: "True of two ints ==", group: groupEquality,
		body: "x, y := 1, 1\n\tgotest.True(t, x == y)", rules: []string{simplify}, want: "gotest.Equal(t, x, y)", verdict: "pass"},
	{Desc: "False of two structs holding distinct pointers ==", group: groupEquality, decls: "type box struct{ p *int }\n",
		body: "a, b := box{new(int)}, box{new(int)}\n\tgotest.False(t, a == b)", verdict: "pass"},
	{Desc: "True of an any holding 1 == 1", group: groupEquality,
		body: "var v any = 1\n\tgotest.True(t, v == 1)", rules: []string{simplify}, want: "gotest.Equal(t, 1, v)", verdict: "pass"},

	// An explicit type argument converts the operand before Equal compares it.
	{Desc: "Equal[any] of nil and a nil *myErr", group: groupTypeArgs, decls: myErr,
		body: "var p *myErr\n\tgotest.Equal[any](t, nil, p)", verdict: "fail"},
	{Desc: "Equal[error] of nil and a nil *myErr", group: groupTypeArgs, decls: myErr,
		body: "var p *myErr\n\tgotest.Equal[error](t, nil, p)", verdict: "fail"},
	{Desc: "Equal[any] of nil and a nil slice", group: groupTypeArgs,
		body: "var s []int\n\tgotest.Equal[any](t, nil, s)", verdict: "fail"},
	{Desc: "Equal of nil and a nil slice", group: groupTypeArgs,
		body: "var s []int\n\tgotest.Equal(t, nil, s)", rules: []string{simplify}, want: "gotest.Nil(t, s)", verdict: "pass"},
	{Desc: "Equal[any] of \"\" and an empty named string", group: groupTypeArgs, decls: "type S string\n",
		body: "v := S(\"\")\n\tgotest.Equal[any](t, \"\", v)", verdict: "fail"},
	{Desc: "Equal[any] of a length and a float constant", group: groupTypeArgs,
		body: "xs := []int{1, 2, 3}\n\tgotest.Equal[any](t, len(xs), 3.0)", verdict: "fail"},
	{Desc: "Equal[any] of true and a bool", group: groupTypeArgs,
		body: "ok := true\n\tgotest.Equal[any](t, true, ok)", verdict: "pass"},
	{Desc: "Equal[string] of \"\" and an empty string", group: groupTypeArgs,
		body: "s := \"\"\n\tgotest.Equal[string](t, \"\", s)", verdict: "pass"},
	{Desc: "Equal of \"\" and an empty string", group: groupTypeArgs,
		body: "s := \"\"\n\tgotest.Equal(t, \"\", s)", rules: []string{simplify}, want: "gotest.Empty(t, s)", verdict: "pass"},
	{Desc: "Equal of a length and a float constant", group: groupTypeArgs,
		body: "xs := []int{1, 2, 3}\n\tgotest.Equal(t, len(xs), 3.0)", rules: []string{simplify}, want: "gotest.Len(t, xs, 3.0)", verdict: "pass"},

	// errors.Is matches a nil target to a nil error; ErrorIs fails it.
	{Desc: "True of errors.Is with a target holding nil", group: groupErrorsIs, imports: []string{"errors"},
		body: "var err, target error\n\tgotest.True(t, errors.Is(err, target))", rules: []string{simplify}, verdict: "pass"},
	{Desc: "True of errors.Is with a nil target", group: groupErrorsIs, imports: []string{"errors"},
		body: "var err error\n\tgotest.True(t, errors.Is(err, nil))", rules: []string{simplify}, want: "gotest.NoError(t, err)", verdict: "pass"},

	// A guard fails the assertion on every input; its replacement would not.
	{Desc: "ErrorIs with a nil target", group: groupGuards,
		body: "var err error\n\tgotest.ErrorIs(t, err, nil)", rules: []string{simplify}, verdict: "fail"},
	{Desc: "ErrorContains with an empty substring", group: groupGuards, imports: []string{"errors"},
		body: "err := errors.New(\"boom\")\n\tgotest.ErrorContains(t, err, \"\")", rules: []string{simplify}, verdict: "fail"},

	// A removed assertion must fail wherever the one after it does.
	{Desc: "NotNil of a string before Contains", group: groupRedundant,
		body: "s := \"abc\"\n\tgotest.NotNil(t, s)\n\tgotest.Contains(t, s, \"b\")", rules: []string{typeGuard}, verdict: "fail"},
	{Desc: "NotNil of a string before NotEmpty", group: groupRedundant,
		body: "s := \"abc\"\n\tgotest.NotNil(t, s)\n\tgotest.NotEmpty(t, s)", rules: []string{typeGuard}, verdict: "fail"},
	{Desc: "NotEmpty of an empty string before Contains of an empty needle", group: groupRedundant,
		body: "s := \"\"\n\tgotest.NotEmpty(t, s)\n\tgotest.Contains(t, s, \"\")", verdict: "fail"},
	{Desc: "NotNil of a slice before Contains", group: groupRedundant,
		body: "s := []int{1}\n\tgotest.NotNil(t, s)\n\tgotest.Contains(t, s, 1)", rules: []string{redundant}, gone: "gotest.NotNil(t, s)", verdict: "pass"},
	{Desc: "NotEmpty of a string before Contains of a non-empty needle", group: groupRedundant,
		body: "s := \"abc\"\n\tgotest.NotEmpty(t, s)\n\tgotest.Contains(t, s, \"b\")", rules: []string{redundant}, gone: "gotest.NotEmpty(t, s)", verdict: "pass"},
	{Desc: "NotNil of a field before Contains", group: groupRedundant, decls: "type box struct{ items []int }\n",
		body: "b := box{items: []int{1}}\n\tgotest.NotNil(t, b.items)\n\tgotest.Contains(t, b.items, 1)", rules: []string{redundant}, gone: "gotest.NotNil(t, b.items)", verdict: "pass"},
	{Desc: "NotEmpty of a map element before Len", group: groupRedundant,
		body: "m := map[string][]int{\"k\": {1}}\n\tgotest.NotEmpty(t, m[\"k\"])\n\tgotest.Len(t, m[\"k\"], 1)", rules: []string{redundant}, gone: "gotest.NotEmpty(t, m[\"k\"])", verdict: "pass"},
	{Desc: "NotNil of a slice before Len", group: groupRedundant,
		body: "s := []int{1}\n\tgotest.NotNil(t, s)\n\tgotest.Len(t, s, 1)", rules: []string{redundant}, gone: "gotest.NotNil(t, s)", verdict: "pass"},
	{Desc: "NotNil of a slice before NotEmpty", group: groupRedundant,
		body: "s := []int{1}\n\tgotest.NotNil(t, s)\n\tgotest.NotEmpty(t, s)", rules: []string{redundant}, gone: "gotest.NotNil(t, s)", verdict: "pass"},
	{Desc: "NotNil of a type parameter over []int before Contains", group: groupRedundant, decls: "func check[P ~[]int](t *testing.T, p P) {\n\tgotest.NotNil(t, p)\n\tgotest.Contains(t, p, 1)\n}\n",
		body: "check(t, []int{1})", rules: []string{redundant}, gone: "gotest.NotNil(t, p)", verdict: "pass"},
	{Desc: "NotEmpty of a slice before Len of 01", group: groupRedundant,
		body: "xs := []int{1}\n\tgotest.NotEmpty(t, xs)\n\tgotest.Len(t, xs, 01)", rules: []string{redundant}, gone: "gotest.NotEmpty(t, xs)", verdict: "pass"},
	{Desc: "NotNil of a slice before Len of 0x1", group: groupRedundant,
		body: "xs := []int{1}\n\tgotest.NotNil(t, xs)\n\tgotest.Len(t, xs, 0x1)", rules: []string{redundant}, gone: "gotest.NotNil(t, xs)", verdict: "pass"},

	// NotNil fails its type guard on what an interface or a type parameter
	// holds; the assertion after it accepts the value.
	{Desc: "NotNil of an any holding a string before Len", group: groupRedundantIface,
		body: "m := map[string]any{\"name\": \"abc\"}\n\tgotest.NotNil(t, m[\"name\"])\n\tgotest.Len(t, m[\"name\"], 3)", rules: []string{simplify}, verdict: "fail"},
	{Desc: "NotNil of an any holding a string before NotEmpty", group: groupRedundantIface,
		body: "var v any = \"abc\"\n\tgotest.NotNil(t, v)\n\tgotest.NotEmpty(t, v)", rules: []string{simplify}, verdict: "fail"},
	{Desc: "NotNil of an any holding a string before Contains", group: groupRedundantIface,
		body: "var v any = \"abc\"\n\tgotest.NotNil(t, v)\n\tgotest.Contains(t, v, \"b\")", rules: []string{simplify}, verdict: "fail"},
	{Desc: "NotNil of a type parameter holding a string before NotEmpty", group: groupRedundantIface, decls: "func check[P any](t *testing.T, p P) {\n\tgotest.NotNil(t, p)\n\tgotest.NotEmpty(t, p)\n}\n",
		body: "check(t, \"abc\")", verdict: "fail"},

	// Len of zero accepts the nil and the empty operand, in whatever base the
	// zero is written.
	{Desc: "NotEmpty of an empty slice before Len of 0x0", group: groupRedundantZero,
		body: "xs := []int{}\n\tgotest.NotEmpty(t, xs)\n\tgotest.Len(t, xs, 0x0)", verdict: "fail"},
	{Desc: "NotEmpty of an empty slice before Len of 0b0", group: groupRedundantZero,
		body: "xs := []int{}\n\tgotest.NotEmpty(t, xs)\n\tgotest.Len(t, xs, 0b0)", verdict: "fail"},
	{Desc: "NotEmpty of an empty slice before Len of 0o0", group: groupRedundantZero,
		body: "xs := []int{}\n\tgotest.NotEmpty(t, xs)\n\tgotest.Len(t, xs, 0o0)", verdict: "fail"},
	{Desc: "NotEmpty of an empty slice before Len of 00", group: groupRedundantZero,
		body: "xs := []int{}\n\tgotest.NotEmpty(t, xs)\n\tgotest.Len(t, xs, 00)", verdict: "fail"},
	{Desc: "NotEmpty of an empty slice before Len of 0_0", group: groupRedundantZero,
		body: "xs := []int{}\n\tgotest.NotEmpty(t, xs)\n\tgotest.Len(t, xs, 0_0)", verdict: "fail"},
	{Desc: "NotNil of a nil slice before Len of 0x0", group: groupRedundantZero,
		body: "var xs []int\n\tgotest.NotNil(t, xs)\n\tgotest.Len(t, xs, 0x0)", verdict: "fail"},
	{Desc: "NotNil of a nil map before Len of 0b0", group: groupRedundantZero,
		body: "var m map[string]int\n\tgotest.NotNil(t, m)\n\tgotest.Len(t, m, 0b0)", verdict: "fail"},
	{Desc: "NotEmpty of an empty string before Len of 0x0", group: groupRedundantZero,
		body: "s := \"\"\n\tgotest.NotEmpty(t, s)\n\tgotest.Len(t, s, 0x0)", verdict: "fail"},
	{Desc: "NotEmpty with a message before Len of 0x0", group: groupRedundantZero,
		body: "xs := []int{}\n\tgotest.NotEmpty(t, xs, \"first\")\n\tgotest.Len(t, xs, 0x0)", verdict: "fail"},
	{Desc: "NotEmpty before True of a length == 0x0", group: groupRedundantZero,
		body: "xs := []int{}\n\tgotest.NotEmpty(t, xs)\n\tgotest.True(t, len(xs) == 0x0)", rules: []string{simplify}, want: "gotest.Len(t, xs, 0x0)", verdict: "fail"},
	{Desc: "NotEmpty of an empty slice before Len of 0", group: groupRedundantZero,
		body: "xs := []int{}\n\tgotest.NotEmpty(t, xs)\n\tgotest.Len(t, xs, 0)", rules: []string{simplify}, want: "gotest.Empty(t, xs)", verdict: "fail"},
	{Desc: "NotEmpty of an empty slice before Len of a constant zero", group: groupRedundantZero, decls: "const zero = 0\n",
		body: "xs := []int{}\n\tgotest.NotEmpty(t, xs)\n\tgotest.Len(t, xs, zero)", verdict: "fail"},

	// Each assertion evaluates its own operand: a call or a receive is no repeat.
	{Desc: "NotEmpty of a call before Len of the same call", group: groupImpure,
		body: "q := []string{\"a\"}\n\tpop := func() []string {\n\t\tout := q\n\t\tq = nil\n\t\treturn out\n\t}\n\tgotest.NotEmpty(t, pop())\n\tgotest.Len(t, pop(), 1)", verdict: "fail"},
	{Desc: "Error of a call before ErrorIs of the same call", group: groupImpure, imports: []string{"errors"}, decls: "var errBoom = errors.New(\"boom\")\n",
		body: "errs := []error{errBoom, nil}\n\tnext := func() error {\n\t\terr := errs[0]\n\t\terrs = errs[1:]\n\t\treturn err\n\t}\n\tgotest.Error(t, next())\n\tgotest.ErrorIs(t, next(), errBoom)", verdict: "fail"},
	{Desc: "NotEmpty of a receive before Len of a receive", group: groupImpure,
		body: "ch := make(chan []int, 2)\n\tch <- []int{1}\n\tch <- nil\n\tgotest.NotEmpty(t, <-ch)\n\tgotest.Len(t, <-ch, 1)", verdict: "fail"},
	{Desc: "NotNil of an element at a called index before Contains", group: groupImpure,
		body: "xs := [][]int{{1}, nil}\n\ti := -1\n\tnext := func() int {\n\t\ti++\n\t\treturn i\n\t}\n\tgotest.NotNil(t, xs[next()])\n\tgotest.Contains(t, xs[next()], 1)", verdict: "fail"},
	// A call among the second assertion's other arguments runs before it
	// reads the operand, and may write it.
	{Desc: "Error before ErrorIs whose target call sets the error", group: groupImpure, imports: []string{"errors"}, decls: "var errBoom = errors.New(\"boom\")\n",
		body: "var err error\n\ttarget := func() error {\n\t\terr = errBoom\n\t\treturn errBoom\n\t}\n\tgotest.Error(t, err)\n\tgotest.ErrorIs(t, err, target())", verdict: "fail"},
	{Desc: "NotEmpty before Contains whose needle call appends", group: groupImpure,
		body: "var xs []int\n\tadd := func() int {\n\t\txs = append(xs, 1)\n\t\treturn 1\n\t}\n\tgotest.NotEmpty(t, xs)\n\tgotest.Contains(t, xs, add())", verdict: "fail"},
}

// rowPkg names the package row i is staged in.
func rowPkg(i int) string { return fmt.Sprintf("row%02d", i) }

func rowSource(i int, row *rewriteRow) string {
	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\nimport (\n\t\"testing\"\n", rowPkg(i))
	for _, imp := range row.imports {
		fmt.Fprintf(&b, "\t%q\n", imp)
	}
	b.WriteString("\n\t\"github.com/mvrahden/go-test/pkg/gotest\"\n)\n\n")
	if row.decls != "" {
		b.WriteString(row.decls + "\n")
	}
	fmt.Fprintf(&b, "func TestRow(t *testing.T) {\n\t%s\n}\n", row.body)
	return b.String()
}

// BeforeAll stages every row, lints them, records each row's verdict, applies
// lint's fixes, then vets and runs every row again.
func (s *LinterRewritesTestSuite) BeforeAll(t *gotest.T) {
	root, err := testkit.RepoRoot()
	gotest.NoError(t, err)
	s.dir, err = os.MkdirTemp("", "gotest-rewrites-")
	gotest.NoError(t, err)
	gotest.NoError(t, testkit.WriteModule(root, s.dir, "rewrites"))
	for i := range rewriteRows {
		pkg := filepath.Join(s.dir, rowPkg(i))
		gotest.NoError(t, os.MkdirAll(pkg, 0o750))
		gotest.NoError(t, os.WriteFile(filepath.Join(pkg, "row_test.go"), []byte(rowSource(i, &rewriteRows[i])), 0o600))
	}

	s.before, _ = rowVerdicts(t, s.dir)
	s.findings = rowFindings(t, s.dir)

	// Each row is a package of its own, so its verdict reads only its own
	// fix. One lint -fix and one go vet take them all; only when either
	// objects is each row fixed and vetted alone, to say which one it was.
	s.fixed = map[string]string{}
	s.fixErr = map[string]string{}
	fixes := make([]string, len(rewriteRows))
	if fixRow(t, s.dir, "...") != "" {
		slots := make(chan struct{}, 8)
		waits := make([]func(), len(rewriteRows))
		for i := range rewriteRows {
			waits[i] = gotest.Go(t, func() {
				slots <- struct{}{}
				defer func() { <-slots }()
				fixes[i] = fixRow(t, s.dir, rowPkg(i))
			})
		}
		for _, wait := range waits {
			wait()
		}
	}
	for i := range rewriteRows {
		src, err := os.ReadFile(filepath.Join(s.dir, rowPkg(i), "row_test.go"))
		gotest.NoError(t, err)
		s.fixed[rowPkg(i)] = string(src)
		s.fixErr[rowPkg(i)] = fixes[i]
	}
	s.after, s.afterOut = rowVerdicts(t, s.dir)
}

func (s *LinterRewritesTestSuite) AfterAll(t *gotest.T) {
	if s.dir != "" {
		gotest.NoError(t, os.RemoveAll(s.dir))
	}
}

func (s *LinterRewritesTestSuite) TestNilChecks(t *gotest.T) {
	t.When("an assertion checks an operand against nil", func(w *gotest.T) {
		w.It("a nil comparison of a concrete pointer is not rewritten into an error assertion", func(it *gotest.T) {
			s.checkRows(it, groupConcrete)
		})
		w.It("a Nil check of an interface is reported without a fix", func(it *gotest.T) {
			s.checkRows(it, groupInterface)
		})
		w.It("a type parameter is read as its core type and unsafe.Pointer as nilable", func(it *gotest.T) {
			s.checkRows(it, groupCore)
		})
	})
}

func (s *LinterRewritesTestSuite) TestBoolLiterals(t *gotest.T) {
	t.When("an assertion compares an operand with a bool literal", func(w *gotest.T) {
		w.It("the comparison is rewritten into True or False only for an operand of type bool", func(it *gotest.T) {
			s.checkRows(it, groupBool)
		})
	})
}

func (s *LinterRewritesTestSuite) TestErrorMessages(t *gotest.T) {
	t.When("an assertion searches the result of an Error call", func(w *gotest.T) {
		w.It("the search is rewritten into ErrorContains only on a receiver that implements error", func(it *gotest.T) {
			s.checkRows(it, groupErrorMsg)
		})
	})
}

func (s *LinterRewritesTestSuite) TestOrderings(t *gotest.T) {
	t.When("an assertion states an ordering comparison", func(w *gotest.T) {
		w.It("a float comparison is not rewritten into an ordering assertion", func(it *gotest.T) {
			s.checkRows(it, groupOrdering)
		})
	})
}

func (s *LinterRewritesTestSuite) TestLengths(t *gotest.T) {
	t.When("an assertion checks a length", func(w *gotest.T) {
		w.It("a length check is rewritten only for an operand of a string, slice, map, channel or array type", func(it *gotest.T) {
			s.checkRows(it, groupLen)
		})
	})
}

func (s *LinterRewritesTestSuite) TestEqualities(t *gotest.T) {
	t.When("True or False asserts an == or != comparison", func(w *gotest.T) {
		w.It("pointers are compared with Same, values that reach no pointer with Equal, and nothing else is rewritten", func(it *gotest.T) {
			s.checkRows(it, groupEquality)
		})
	})
}

func (s *LinterRewritesTestSuite) TestTypeArguments(t *gotest.T) {
	t.When("Equal is called with an explicit type argument", func(w *gotest.T) {
		w.It("Equal is not rewritten, since the type argument decides what it compares", func(it *gotest.T) {
			s.checkRows(it, groupTypeArgs)
		})
	})
}

func (s *LinterRewritesTestSuite) TestErrorsIs(t *gotest.T) {
	t.When("True asserts an errors.Is call", func(w *gotest.T) {
		w.It("ErrorIs is named without a fix unless the target is the nil literal", func(it *gotest.T) {
			s.checkRows(it, groupErrorsIs)
		})
	})
}

func (s *LinterRewritesTestSuite) TestGuards(t *gotest.T) {
	t.When("ErrorIs is given a nil target or ErrorContains an empty substring", func(w *gotest.T) {
		w.It("the assertion the guard names is offered without a fix", func(it *gotest.T) {
			s.checkRows(it, groupGuards)
		})
	})
}

func (s *LinterRewritesTestSuite) TestRedundancies(t *gotest.T) {
	t.When("an assertion is followed by one that checks the same operand", func(w *gotest.T) {
		w.It("the first is removed only where the second fails on every input the first fails", func(it *gotest.T) {
			s.checkRows(it, groupRedundant)
		})
		w.It("operands that call a function or receive from a channel are left unreported, since each assertion evaluates its own", func(it *gotest.T) {
			s.checkRows(it, groupImpure)
		})
		w.It("a NotNil of an interface, or of a type parameter with no core type, is left unreported, since it fails values the second accepts", func(it *gotest.T) {
			s.checkRows(it, groupRedundantIface)
		})
		w.It("a NotNil or NotEmpty before a Len of zero is left unreported in whatever base the zero is written, since Len of zero accepts the nil and the empty operand", func(it *gotest.T) {
			s.checkRows(it, groupRedundantZero)
		})
	})
}

func (s *LinterRewritesTestSuite) TestWrapperFixes(t *gotest.T) {
	t.When("lint -fix rewrites a benchmark that loops and asserts through b.B()", func(w *gotest.T) {
		src := fixedEscapes(w)
		w.It("the loop and the assertion call the gotest.B directly", func(it *gotest.T) {
			gotest.Contains(it, src, "for b.Loop() {\n\t\tgotest.Equal(b, 4, 2*2)")
			gotest.Contains(it, src, "for b.Loop() {\n\t\ttime.Sleep(")
			gotest.NotContains(it, src, "b.B().Loop")
		})
		w.It("Setenv and TempDir through b.B() call the gotest.B directly", func(it *gotest.T) {
			gotest.Contains(it, src, "\tb.Setenv(\"GOTEST_ESCAPES\", \"1\")\n\t_ = b.TempDir()\n")
			gotest.NotContains(it, src, "b.B().Setenv")
			gotest.NotContains(it, src, "b.B().TempDir")
		})
	})
}

// fixedEscapes is the lintescapes fixture as lint -fix leaves it.
func fixedEscapes(t *gotest.T) string {
	root, err := testkit.RepoRoot()
	gotest.NoError(t, err)
	dir, err := testkit.StagePackage(root, filepath.Join("..", "testdata", "lintescapes"), t.TempDir(), "lintescapesmod")
	gotest.NoError(t, err)
	fix, err := testkit.RunCLI(t.Context(), dir, "lint", "-fix", "./")
	gotest.NoError(t, err)
	gotest.NotEqual(t, 2, fix.Exit, "stderr: %s", fix.Stderr)
	data, err := os.ReadFile(filepath.Join(dir, "escapes_suite_test.go"))
	gotest.NoError(t, err)
	return string(data)
}

// checkRows holds each row of group to its findings, its fix, and a verdict
// the fix leaves as it was.
func (s *LinterRewritesTestSuite) checkRows(t *gotest.T, group string) {
	type indexed struct {
		Desc string
		i    int
		row  *rewriteRow
	}
	var rows []indexed
	for i := range rewriteRows {
		if row := &rewriteRows[i]; row.group == group {
			rows = append(rows, indexed{Desc: row.Desc, i: i, row: row})
		}
	}
	gotest.NotEmpty(t, rows)
	for t, r := range gotest.Each(t, rows) {
		pkg := rowPkg(r.i)
		src := rowSource(r.i, r.row)
		gotest.Equal(t, r.row.verdict, s.before[pkg], "source:\n%s", src)
		fixed := s.fixed[pkg]
		gotest.Empty(t, s.fixErr[pkg], "fixed source:\n%s", fixed)
		gotest.Equal(t, s.before[pkg], s.after[pkg], "go test after the fix:\n%s\nfixed source:\n%s", s.afterOut[pkg], fixed)
		switch {
		case r.row.gone != "":
			gotest.NotContains(t, fixed, "\t"+r.row.gone+"\n")
		case r.row.want == "":
			gotest.Equal(t, src, fixed)
		default:
			gotest.Contains(t, fixed, "\t"+r.row.want+"\n")
		}
		gotest.Equal(t, r.row.rules, s.findings[pkg], "source:\n%s", src)
	}
}

// rowFindings lints dir and returns the categories of the assertion rules
// reported in each row's package, sorted.
func rowFindings(t *gotest.T, dir string) map[string][]string {
	run, err := testkit.RunCLI(t.Context(), dir, "lint", "-json", "./...")
	gotest.NoError(t, err)
	var byPkg map[string]map[string][]lintDiagnostic
	gotest.NoError(t, json.Unmarshal([]byte(run.Stdout), &byPkg), "stdout: %s\nstderr: %s", run.Stdout, run.Stderr)
	got := map[string][]string{}
	for _, analyzers := range byPkg {
		for _, d := range analyzers["gotestlint"] {
			if !strings.HasPrefix(d.Category, "assertion-") {
				continue
			}
			pkg := filepath.Base(filepath.Dir(posnFile(d.Posn)))
			if !slices.Contains(got[pkg], d.Category) {
				got[pkg] = append(got[pkg], d.Category)
			}
		}
	}
	for _, cats := range got {
		slices.Sort(cats)
	}
	return got
}

// rowVerdicts runs every row with go test -json and returns TestRow's verdict
// per package, with what go test printed for each package and, after it, how
// the run ended; a package that does not build has no verdict.
func rowVerdicts(t *gotest.T, dir string) (verdicts, output map[string]string) {
	cmd := exec.CommandContext(t.Context(), "go", "test", "-json", "-count=1", "./...")
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run() // failing rows exit non-zero; their verdicts are the result
	gotest.NoError(t, t.Context().Err(), "go test was cut short: %v", err)
	verdicts, output = map[string]string{}, map[string]string{}
	for _, ev := range testkit.ParseEvents(stdout.Bytes()) {
		pkg := filepath.Base(ev.Package)
		if ev.Package == "" {
			pkg = filepath.Base(ev.ImportPath) // a build event
		}
		if ev.Output != "" {
			output[pkg] += ev.Output
		} else if ev.Test == "" {
			output[pkg] += "<" + ev.Action + ">\n"
		}
		if ev.Test != "TestRow" {
			continue
		}
		switch ev.Action {
		case "pass", "fail", "skip":
			verdicts[pkg] = ev.Action
		}
	}
	ended := fmt.Sprintf("\ngo test ended: %v\nstderr: %s", err, stderr.String())
	for i := range rewriteRows {
		output[rowPkg(i)] += ended
	}
	gotest.NotEmpty(t, verdicts, "go test output:\n%s%s", stdout.String(), ended)
	return verdicts, output
}

// fixRow applies lint's fixes to pkg in dir and vets it, returning what
// went wrong; empty when the fixed package is clean.
func fixRow(t *gotest.T, dir, pkg string) string {
	fix, err := testkit.RunCLI(t.Context(), dir, "lint", "-fix", "./"+pkg)
	gotest.NoError(t, err)
	// 0: nothing left; 3: findings left that offer no fix.
	if fix.Exit != 0 && fix.Exit != 3 {
		return fmt.Sprintf("lint -fix exit %d: %s", fix.Exit, fix.Stderr)
	}
	cmd := exec.CommandContext(t.Context(), "go", "vet", "./"+pkg) //nolint:gosec // G204: a package this suite staged
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		return "go vet: " + string(out)
	}
	return ""
}

// posnFile is the file of a "file:line:col" position; a Windows drive
// letter's colon is not a separator.
func posnFile(posn string) string {
	file := posn
	for range 2 {
		i := strings.LastIndex(file, ":")
		if i < 0 || strings.Trim(file[i+1:], "0123456789") != "" {
			break
		}
		file = file[:i]
	}
	return file
}
