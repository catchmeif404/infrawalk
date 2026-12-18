package main

import (
	"fmt"
	"os"

	"github.com/catchmeif404/infrawalk/internal/space"
	"github.com/spf13/cobra"
)

func newSpaceCmd() *cobra.Command {
	var dir, from string
	cmd := &cobra.Command{
		Use:   "space",
		Short: "List and make work spaces (independent copies of the map)",
		Long: "A work space is a map of its own in spaces/<name>/: start it from the current map,\n" +
			"from a target, or empty, and change anything in it. Sync never writes there; the\n" +
			"viewer compares a copied space with the current map. See docs/SPACES.md.",
	}
	list := &cobra.Command{
		Use:   "list",
		Short: "List the work spaces",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := dirArg([]string{dir})
			if err != nil {
				return err
			}
			spaces := space.List(root)
			if len(spaces) == 0 {
				fmt.Println("No work spaces. Make one with: infrawalk space new \"<title>\"")
				return nil
			}
			for _, s := range spaces {
				based := "empty"
				if s.BasedOnCurrent {
					based = "copied from the current map"
				}
				fmt.Printf("%-24s %s (%s)\n", s.Name, s.Title, based)
			}
			return nil
		},
	}
	create := &cobra.Command{
		Use:   "new <title>",
		Short: "Make a work space",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := dirArg([]string{dir})
			if err != nil {
				return err
			}
			info, err := space.Create(root, args[0], from)
			if err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "infrawalk: made %s/%s (%s)\n", space.Dir, info.Name, info.Title)
			return nil
		},
	}
	create.Flags().StringVar(&from, "from", space.FromCurrent, "start from: current, empty, or target:<name> (the target block is removed)")
	cmd.PersistentFlags().StringVar(&dir, "dir", ".", "map folder")
	cmd.AddCommand(list, create)
	return cmd
}
