// Package space manages work spaces (docs/SPACES.md): independent copies of a
// map in spaces/<name>/, each a map folder of its own, made from the current
// map, from a target, or empty. Sync never touches them.
package space

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/catchmeif404/infrawalk/internal/edit"
	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/validate"
	"github.com/hashicorp/hcl/v2"
)

// Dir is the folder, inside a map folder, that holds the work spaces.
const Dir = lang.SpacesDir

// Files written into a new space.
const (
	SettingsFile = "infrawalk" + lang.FileSuffix
	MapFile      = "map" + lang.FileSuffix
)

// Ways to start a space (From). A target is FromTarget + its name.
const (
	FromCurrent = "current"
	FromEmpty   = "empty"
	FromTarget  = "target:"
)

// maxName keeps folder names short; the title can be long.
const maxName = 40

// namePattern is a space folder name: never a path.
var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// ErrName is returned for a space name that is not a plain folder name.
var ErrName = errors.New("a space name is lowercase letters, digits and -")

// Info describes one space.
type Info struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	// BasedOnCurrent spaces are compared with the current map.
	BasedOnCurrent bool `json:"basedOnCurrent"`
}

// Path is the folder of space name in the map folder root.
func Path(root, name string) (string, error) {
	if !namePattern.MatchString(name) {
		return "", fmt.Errorf("%w: %q", ErrName, name)
	}
	return filepath.Join(root, Dir, name), nil
}

// Existing is the folder of space name, which must be a real folder (not a
// link that could lead outside the map folder).
func Existing(root, name string) (string, error) {
	dir, err := Path(root, name)
	if err != nil {
		return "", err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("no work space %q", name)
	}
	return dir, nil
}

// List reads the spaces of root, sorted by name.
func List(root string) []Info {
	entries, err := os.ReadDir(filepath.Join(root, Dir))
	if err != nil {
		return nil
	}
	var out []Info
	for _, e := range entries {
		if !e.IsDir() || !namePattern.MatchString(e.Name()) {
			continue
		}
		cfg, _ := lang.Load(filepath.Join(root, Dir, e.Name()))
		info := Info{Name: e.Name(), Title: e.Name()}
		if cfg != nil {
			if cfg.Title != "" {
				info.Title = cfg.Title
			}
			info.Description = cfg.Description
			info.BasedOnCurrent = cfg.BasedOn == lang.BasedOnCurrent
		}
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Create makes a new space from title. from is FromCurrent, FromEmpty or
// FromTarget+name. The new space must validate, or nothing is left behind.
func Create(root, title, from string) (Info, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return Info{}, errors.New("a space needs a title")
	}
	if err := os.MkdirAll(filepath.Join(root, Dir), 0o755); err != nil {
		return Info{}, err
	}
	var body []byte
	basedOn := ""
	switch {
	case from == FromEmpty:
	case from == FromCurrent || strings.HasPrefix(from, FromTarget):
		var err error
		body, err = Copy(root, strings.TrimPrefix(from, FromTarget), from != FromCurrent)
		if err != nil {
			return Info{}, err
		}
		basedOn = lang.BasedOnCurrent
	default:
		return Info{}, fmt.Errorf("start a space from %q, %q or %q<name>", FromCurrent, FromEmpty, FromTarget)
	}
	// Claim a free folder name; Mkdir fails if another process took it first.
	name, dir := "", ""
	for i := 1; ; i++ {
		name = freeName(root, title, i)
		dir = filepath.Join(root, Dir, name)
		err := os.Mkdir(dir, 0o755)
		if err == nil {
			break
		}
		if !os.IsExist(err) {
			return Info{}, err
		}
	}
	if err := os.WriteFile(filepath.Join(dir, SettingsFile), settings(title, basedOn), 0o644); err != nil {
		return Info{}, err
	}
	if len(body) > 0 {
		if err := os.WriteFile(filepath.Join(dir, MapFile), body, 0o644); err != nil {
			return Info{}, err
		}
	}
	if diags := validate.Run(dir).Diags; diags.HasErrors() {
		_ = os.RemoveAll(dir)
		return Info{}, fmt.Errorf("the new space did not validate, so it was not kept: %s", firstError(diags))
	}
	// A target becomes the space: its block goes (docs/SPACES.md 3).
	if target, ok := strings.CutPrefix(from, FromTarget); ok {
		if _, err := edit.Remove(root, lang.BlockTarget, []string{target}, ""); err != nil {
			_ = os.RemoveAll(dir)
			return Info{}, fmt.Errorf("the target block could not be removed, so no space was made: %w", err)
		}
	}
	return Info{Name: name, Title: title, BasedOnCurrent: basedOn != ""}, nil
}

// Rename sets the title of space name.
func Rename(root, name, title string) error {
	dir, err := Existing(root, name)
	if err != nil {
		return err
	}
	title = strings.TrimSpace(title)
	if title == "" {
		return errors.New("a space needs a title")
	}
	_, err = edit.Apply(dir, edit.Upsert{BlockType: lang.BlockInfrawalk, Set: map[string]string{lang.AttrTitle: edit.Quote(title)}, File: SettingsFile})
	return err
}

// Delete removes space name: its map files, then its folder. A space that
// holds anything else is left alone (undo brings back map files only).
func Delete(root, name string) error {
	dir, err := Existing(root, name)
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var other []string
	for _, e := range entries {
		if e.IsDir() || !e.Type().IsRegular() || !lang.IsMapFile(e.Name()) {
			other = append(other, e.Name())
		}
	}
	if len(other) > 0 {
		return fmt.Errorf("the work space %q holds other files (%s); delete it by hand", name, strings.Join(other, ", "))
	}
	for _, e := range entries {
		if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
			return err
		}
	}
	return os.Remove(dir)
}

// freeName makes a folder name from title; try counts up past taken names.
func freeName(root, title string, try int) string {
	base := strings.Trim(strings.ReplaceAll(edit.LabelPart(strings.ReplaceAll(title, "/", " ")), "_", "-"), "-")
	if base == "" || base == "x" {
		base = "space"
	}
	if len(base) > maxName {
		base = strings.TrimRight(base[:maxName], "-")
	}
	name := base
	for i := 2; ; i++ {
		if i > try {
			if _, err := os.Lstat(filepath.Join(root, Dir, name)); os.IsNotExist(err) {
				return name
			}
		}
		name = fmt.Sprintf("%s-%d", base, i)
	}
}

func settings(title, basedOn string) []byte {
	var b strings.Builder
	b.WriteString("# A work space (docs/SPACES.md): a map of its own. Sync never writes here.\n\n")
	b.WriteString("infrawalk {\n")
	fmt.Fprintf(&b, "  %s = %s\n", lang.AttrTitle, edit.Quote(title))
	if basedOn != "" {
		fmt.Fprintf(&b, "  %s = %s\n", lang.AttrBasedOn, edit.Quote(basedOn))
	}
	b.WriteString("}\n")
	return []byte(b.String())
}

func firstError(diags hcl.Diagnostics) string {
	for _, d := range diags {
		if d.Severity == hcl.DiagError {
			return d.Summary + ": " + d.Detail
		}
	}
	return ""
}
