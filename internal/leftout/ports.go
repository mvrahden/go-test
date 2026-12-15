package leftout

import (
	"slices"
	"strings"
)

// port is a platform go builds for.
type port struct{ os, arch string }

// ports are the platforms go builds for. One missing here is never tried;
// one go no longer builds for fails its load.
var ports = parsePorts(`aix/ppc64 android/386 android/amd64 android/arm android/arm64 darwin/amd64 darwin/arm64
dragonfly/amd64 freebsd/386 freebsd/amd64 freebsd/arm freebsd/arm64 illumos/amd64 ios/amd64 ios/arm64 js/wasm
linux/386 linux/amd64 linux/arm linux/arm64 linux/loong64 linux/mips linux/mips64 linux/mips64le linux/mipsle
linux/ppc64 linux/ppc64le linux/riscv64 linux/s390x netbsd/386 netbsd/amd64 netbsd/arm netbsd/arm64
openbsd/386 openbsd/amd64 openbsd/arm openbsd/arm64 openbsd/ppc64 openbsd/riscv64 plan9/386 plan9/amd64
plan9/arm solaris/amd64 wasip1/wasm windows/386 windows/amd64 windows/arm64`)

func parsePorts(s string) []port {
	var out []port
	for _, f := range strings.Fields(s) {
		goos, goarch, _ := strings.Cut(f, "/")
		out = append(out, port{goos, goarch})
	}
	return out
}

// platformTags are the tags the platform decides, with those no build sets.
var platformTags = func() map[string]bool {
	m := map[string]bool{"unix": true, "gc": true, "gccgo": true, "ignore": true}
	for _, p := range ports {
		m[p.os], m[p.arch] = true, true
	}
	return m
}()

// nearest are the ports from the host on: its own system first, then the
// common ones.
func nearest(host port) []port {
	index := func(list []string, s string) int {
		if i := slices.Index(list, s); i >= 0 {
			return i
		}
		return len(list)
	}
	systems := []string{host.os, "linux", "darwin", "windows"}
	arches := []string{host.arch, "amd64", "arm64"}
	rank := func(p port) int { return index(systems, p.os)*10 + index(arches, p.arch) }
	out := slices.Clone(ports)
	if !slices.Contains(out, host) {
		out = append(out, host)
	}
	slices.SortStableFunc(out, func(a, b port) int { return rank(a) - rank(b) })
	return out
}

// base is the system whose tag another one's build sets too.
var base = map[string]string{"android": "linux", "illumos": "solaris", "ios": "darwin"}

// platformNeeds says what keeps a file that builds on fits off host.
func platformNeeds(host port, fits []port) []Need {
	var systems []string
	for _, p := range fits {
		if !slices.Contains(systems, p.os) {
			systems = append(systems, p.os)
		}
	}
	systems = slices.DeleteFunc(slices.Clone(systems), func(s string) bool { return base[s] != "" && slices.Contains(systems, base[s]) })
	var needs []Need
	on := host.os
	if !slices.ContainsFunc(fits, func(p port) bool { return p.os == host.os }) {
		if len(systems) == 1 {
			on = systems[0]
			needs = append(needs, Need{"os", on, systemName(on) + " only"})
		} else {
			on = ""
			needs = append(needs, Need{"os-not", host.os, "not on " + systemName(host.os)})
		}
	}
	var arches []string
	for _, p := range fits {
		if (on == "" || p.os == on) && !slices.Contains(arches, p.arch) {
			arches = append(arches, p.arch)
		}
	}
	switch {
	case slices.Contains(arches, host.arch):
	case len(arches) == 1:
		needs = append(needs, Need{"arch", arches[0], arches[0] + " only"})
	default:
		needs = append(needs, Need{"arch-not", host.arch, "not on " + host.arch})
	}
	return needs
}

func systemName(goos string) string {
	switch goos {
	case "linux":
		return "Linux"
	case "darwin":
		return "macOS"
	case "windows":
		return "Windows"
	}
	return goos
}
