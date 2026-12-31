package gotestgen

import (
	"fmt"
	"go/constant"
	"go/types"

	"github.com/mvrahden/go-test/internal/about"
	"golang.org/x/mod/semver"
	"golang.org/x/tools/go/packages"
)

// MinRuntimeVersion is the oldest gotest runtime the CLI supports.
// Raise it when the renderer needs a new runtime symbol or the runner needs
// a new protocol. Never leave it on a retracted release. The extension's
// MIN_CLI_VERSION must be at least this high (a test guards the order).
//
//   - v1.38.0 sends stops on the control channel.
//   - v1.39.0 adds the shared fixture program and benchmark and fuzz constructors.
//   - v1.42.0 reports assertion counts and what each suite process ran.
//   - v1.43.0 names skipped tests for the text run's behavior count.
//   - v1.45.0 reports the case tree for automatic baselines from plain runs.
const MinRuntimeVersion = "v1.45.0"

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

// SupportsExact checks the actual runtime's export data, including local
// replacements. A module version or a control hello alone cannot distinguish
// the older runtime that reports no groups from a verified leaf.
func (lr *LoadResult) SupportsExact() bool {
	const path = about.Repo + "/pkg/gotest"
	for _, p := range []*packages.Package{lr.Ptest, lr.Pxtest} {
		if p == nil || p.Types == nil {
			continue
		}
		runtime := p.Types
		if runtime.Path() != path {
			for _, imp := range runtime.Imports() {
				if imp.Path() == path {
					runtime = imp
					break
				}
			}
		}
		if runtime.Path() == path {
			version, ok := runtime.Scope().Lookup("ExactSelectionVersion").(*types.Const)
			if ok && version.Val().Kind() == constant.Int && constant.Sign(version.Val()) > 0 {
				return true
			}
		}
	}
	return false
}
