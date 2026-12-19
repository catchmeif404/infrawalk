// Command infrawalk-plugin-supabase reads a Supabase organization for
// `infrawalk sync` (source "supabase" blocks). See docs/PLUGINS.md.
package main

import (
	"github.com/catchmeif404/infrawalk/internal/buildversion"
	"github.com/catchmeif404/infrawalk/plugin"
	"github.com/catchmeif404/infrawalk/plugins/supabase"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	version = buildversion.Resolve(version)
	plugin.Main(supabase.Plugin{Version: version})
}
