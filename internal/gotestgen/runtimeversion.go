package gotestgen

import (
	"fmt"

	"github.com/mvrahden/go-test/internal/about"
	"golang.org/x/mod/semver"
	"golang.org/x/tools/go/packages"
)

// MinRuntimeVersion is the oldest gotest runtime generated code compiles
// against; bump it when the renderer uses a newer runtime symbol or the
// runner a newer protocol (v1.38.0: the stop travels on the control
// channel; v1.39.0: the shared fixture program and the benchmark and fuzz
// constructors live in the runtime; v1.42.0: the runtime counts each
// test's assertions and reports what a suite process ran, which CI mode's
// gate and the text run's census read; v1.43.0: the runtime names each
// skipped test, which a text run's behavior count reads), and never leave
// it on a retracted release (v1.34.0 is one). The extension's
// MIN_CLI_VERSION is a separate, CLI-side floor that must never fall below
// it (a test guards the order).
const MinRuntimeVersion = "v1.43.0"

// CheckRuntimeVersion refuses to generate against a runtime older than
// MinRuntimeVersion. Replaced and main modules have no version to check.
func CheckRuntimeVersion(loadResults []*LoadResult) error {
	for _, lr := range loadResults {
		for _, p := range []*packages.Package{lr.Ptest, lr.Pxtest} {
			if p == nil {
				continue
			}
			mod := gotestModule(p)
			if mod == nil || mod.Main || mod.Replace != nil || mod.Version == "" {
				continue
			}
			if semver.Compare(mod.Version, MinRuntimeVersion) < 0 {
				// The floor, not @latest: latest may need a newer Go and raise the module's go line.
				return fmt.Errorf("%s %s requires %s %s or newer, but go.mod resolves %s; run: go get -tool %s/cmd/gotest@%s, then use go tool gotest (see README, Install)",
					about.Application, about.ResolvedVersion(), about.Repo, MinRuntimeVersion, mod.Version, about.Repo, MinRuntimeVersion)
			}
			return nil
		}
	}
	return nil
}

func gotestModule(p *packages.Package) *packages.Module {
	for _, imp := range p.Imports {
		if imp.Module != nil && imp.Module.Path == about.Repo {
			return imp.Module
		}
	}
	return nil
}
