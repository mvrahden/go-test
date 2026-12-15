package linthelperreach

import "context"

// DBFixture is a fixture a suite holds.
type DBFixture struct{}

func (f *DBFixture) BeforeAll(context.Context) error  { return nil }
func (f *DBFixture) AfterAll(context.Context) error   { return nil }
func (f *DBFixture) BeforeEach(context.Context) error { return nil }

// StoreFixture is a fixture a benchmark suite holds.
type StoreFixture struct{}

func (f *StoreFixture) BeforeAll(context.Context) error { return nil }
func (f *StoreFixture) AfterAll(context.Context) error  { return nil }

// CacheSharedFixture is a shared fixture no suite declares.
type CacheSharedFixture struct{}

func (f *CacheSharedFixture) BeforeAll(context.Context) error { return nil }
func (f *CacheSharedFixture) AfterAll(context.Context) error  { return nil }

// cache holds the shared fixture outside any suite.
var cache *CacheSharedFixture
