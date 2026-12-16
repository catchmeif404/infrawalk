// Command infrawalk-plugin-cloudflare reads a Cloudflare account for
// `infrawalk sync` (source "cloudflare" blocks). See docs/PLUGINS.md.
package main

import (
	"github.com/catchmeif404/infrawalk/plugin"
	"github.com/catchmeif404/infrawalk/plugins/cloudflare"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	plugin.Main(cloudflare.Plugin{Version: version})
}
