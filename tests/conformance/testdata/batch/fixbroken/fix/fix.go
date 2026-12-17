// Package fix does not compile: it uses context without importing it.
package fix

// DbSharedFixture is bound by the suite next door.
type DbSharedFixture struct{}

func (f *DbSharedFixture) BeforeAll(ctx context.Context) error { return nil }
