package inputhash

import (
	"context"
	"go/token"

	"github.com/mvrahden/go-test/internal/genstub"
	"github.com/mvrahden/go-test/internal/pkgload"
)

// Current hashes the packages of the tree in dir ("" the current
// directory) under the build flags a run recorded, and the settings the go
// command has now. A package the tree no longer holds is left out.
// loadFlags are recorded flags a load takes: without the compile-only ones.
func Current(ctx context.Context, dir string, pkgs, recorded, loadFlags []string) (Hashes, error) {
	hashes, _, err := CurrentWithDirs(ctx, dir, pkgs, recorded, loadFlags)
	return hashes, err
}

// CurrentWithDirs also resolves the package working directories used to
// recheck observed inputs.
func CurrentWithDirs(ctx context.Context, dir string, pkgs, recorded, loadFlags []string) (Hashes, map[string]string, error) {
	if len(pkgs) == 0 {
		return Hashes{}, nil, nil
	}
	settings, err := ReadSettings(ctx, dir, recorded)
	if err != nil {
		return nil, nil, err
	}
	flags, unstub, err := genstub.LoadFlags(dir, pkgs, loadFlags)
	if err != nil {
		return nil, nil, err
	}
	defer unstub()
	roots, err := pkgload.Graph(&pkgload.Config{Context: ctx, Dir: dir, BuildFlags: flags, Tests: true, Fset: token.NewFileSet()}, pkgs...)
	if err != nil {
		return nil, nil, err
	}
	kept := roots[:0]
	dirs := make(map[string]string)
	for _, p := range roots {
		if len(p.GoFiles)+len(p.OtherFiles) > 0 {
			kept = append(kept, p)
			if p.Dir != "" {
				dirs[PackageOf(p)] = p.Dir
			}
		}
	}
	return Packages(kept, settings), dirs, nil
}
