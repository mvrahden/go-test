package withhookcall

import "context"

type CacheSharedFixture struct{ Addr string }

// The owning process runs BeforeAll and AfterAll only, so connecting
// through its own Hydrate runs nothing twice.
func (f *CacheSharedFixture) BeforeAll(ctx context.Context) error { return f.Hydrate(ctx) }
func (f *CacheSharedFixture) AfterAll(ctx context.Context) error  { return f.Dehydrate(ctx) }
func (f *CacheSharedFixture) Hydrate(ctx context.Context) error {
	return f.BeforeAll(ctx) // want `BeforeAll is called by the harness; calling it here runs it twice`
}
func (f *CacheSharedFixture) Dehydrate(context.Context) error { return nil }

// QueueSharedFixture connects through a helper it hands itself to: still its
// own Hydrate, so nothing runs twice.
type QueueSharedFixture struct{}

func (f *QueueSharedFixture) BeforeAll(ctx context.Context) error { return connect(ctx, f) }
func (f *QueueSharedFixture) AfterAll(ctx context.Context) error  { return disconnect(ctx, f) }
func (f *QueueSharedFixture) Hydrate(context.Context) error       { return nil }
func (f *QueueSharedFixture) Dehydrate(context.Context) error     { return nil }

func connect(ctx context.Context, f *QueueSharedFixture) error    { return f.Hydrate(ctx) }
func disconnect(ctx context.Context, f *QueueSharedFixture) error { return f.Dehydrate(ctx) }

// StreamSharedFixture hands itself to a helper that hydrates the fixture it
// holds: that one's Hydrate is not its own, so it runs twice.
type StreamSharedFixture struct {
	Queue *QueueSharedFixture
}

func (f *StreamSharedFixture) BeforeAll(ctx context.Context) error { return hydrateQueue(ctx, f) }
func (f *StreamSharedFixture) AfterAll(context.Context) error      { return nil }
func (f *StreamSharedFixture) Hydrate(context.Context) error       { return nil }
func (f *StreamSharedFixture) Dehydrate(context.Context) error     { return nil }

func hydrateQueue(ctx context.Context, f *StreamSharedFixture) error {
	return f.Queue.Hydrate(ctx) // want `Hydrate is called by the harness; calling it here runs it twice`
}
