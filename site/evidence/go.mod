module example.com/shop

go 1.26.0

tool github.com/mvrahden/go-test/cmd/gotest

require (
	github.com/mvrahden/go-test v1.43.0
	github.com/stretchr/testify v1.12.1
)

require (
	github.com/fsnotify/fsnotify v1.10.1 // indirect
	// x/tools selects Goldmark v1.4.13 (GO-2026-5320). Keep this pin until x/tools upgrades.
	github.com/yuin/goldmark v1.8.8 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	go.yaml.in/yaml/v4 v4.0.0 // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/tools v0.54.0 // indirect
)
