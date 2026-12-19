// Package buildversion resolves the release version for binaries and Go installs.
package buildversion

import (
	"runtime/debug"
	"strings"
)

// Resolve prefers GoReleaser's injected version over module build metadata.
func Resolve(version string) string {
	if version == "dev" {
		if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
			return strings.TrimPrefix(info.Main.Version, "v")
		}
	}
	return version
}
