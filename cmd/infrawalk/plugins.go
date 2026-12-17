package main

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/pluginrun"
	"github.com/spf13/cobra"
)

// envName is an environment variable name.
var envName = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)

func newPluginsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "plugins [dir]",
		Short: "List collector plugins and check the sources in dir",
		Long: "Lists the plugins found in $" + pluginrun.PathEnv + ", PATH, or next to infrawalk (executables named\n" +
			pluginrun.Prefix + "<type>) and, for dir, whether every source block can run.\n" +
			"\"aws\" is built in.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			installed := pluginrun.Installed()
			types := make([]string, 0, len(installed))
			for t := range installed {
				types = append(types, t)
			}
			sort.Strings(types)
			fmt.Printf("built in: %s\n", lang.SourceTypeAWS)
			if len(types) == 0 {
				fmt.Printf("plugins: none found (install %s<type> on PATH)\n", pluginrun.Prefix)
			}
			for _, t := range types {
				d, err := pluginrun.Describe(ctxOf(cmd), installed[t])
				if err != nil {
					fmt.Printf("plugin %s: %s (broken: %v)\n", t, installed[t], err)
					continue
				}
				fmt.Printf("plugin %s %s: %s\n  %s\n", t, d.Version, d.Description, installed[t])
				if d.TokenEnv != "" {
					fmt.Printf("  token: environment variable %s (or the source's token_env)\n", d.TokenEnv)
				}
				for _, c := range d.Config {
					req := ""
					if c.Required {
						req = " (required)"
					}
					fmt.Printf("  config %s%s: %s\n", c.Name, req, c.Description)
				}
			}

			dir, err := dirArg(args)
			if err != nil {
				return err
			}
			cfg, _ := lang.Load(dir)
			if len(cfg.Sources) == 0 {
				return nil
			}
			fmt.Printf("\nsources in %s:\n", dir)
			missing := false
			for _, s := range cfg.Sources {
				status := "ok"
				if s.Type != lang.SourceTypeAWS && installed[s.Type] == "" {
					status, missing = "missing plugin "+pluginrun.Prefix+s.Type, true
				}
				switch env := s.Body.Attrs[lang.AttrToken].Str; {
				case env == "":
				case !envName.MatchString(env):
					// Never echo it: it may be a token pasted by mistake.
					status += ", token_env is not an environment variable name (run infrawalk validate)"
				case os.Getenv(env) == "":
					status += fmt.Sprintf(", %s is not set", env)
				}
				fmt.Printf("  %s %q: %s\n", s.Type, s.Name, strings.TrimPrefix(status, "ok, "))
			}
			if missing {
				return exitInvalid
			}
			return nil
		},
	}
}
