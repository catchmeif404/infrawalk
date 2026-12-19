// Command infrawalk-plugin-railway reads a Railway workspace for
// `infrawalk sync` (source "railway" blocks). See docs/PLUGINS.md.
package main

import (
	"github.com/catchmeif404/infrawalk/internal/buildversion"
	"github.com/catchmeif404/infrawalk/plugin"
	"github.com/catchmeif404/infrawalk/plugins/railway"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	version = buildversion.Resolve(version)
	plugin.Main(railway.Plugin{Version: version})
}
