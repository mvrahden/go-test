package leftout

import "go/build"

// ExportContext is the context of a build for goos/goarch with
// the given tags and toolchain tags.
func ExportContext(goos, goarch string, cgoOn bool, tags, toolTags []string) *Context {
	b := build.Default
	b.GOOS, b.GOARCH, b.CgoEnabled, b.Compiler = goos, goarch, cgoOn, "gc"
	b.BuildTags, b.ToolTags, b.ReleaseTags = tags, toolTags, build.Default.ReleaseTags
	return &Context{build: b}
}
