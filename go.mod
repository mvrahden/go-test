module github.com/mvrahden/go-test

go 1.26.0

require (
	github.com/fsnotify/fsnotify v1.10.1
	go.yaml.in/yaml/v4 v4.0.0
	golang.org/x/mod v0.44.0
	golang.org/x/sys v0.51.0
	golang.org/x/tools v0.54.0
)

require (
	// x/tools selects Goldmark v1.4.13 (GO-2026-5320). Keep this pin until x/tools upgrades.
	github.com/yuin/goldmark v1.8.8 // indirect
	golang.org/x/sync v0.25.0 // indirect
)

// The v1.34.0 tag was moved after the module proxy recorded it, so the proxy and
// GitHub serve different code. Use v1.35.0 or later.
retract v1.34.0
