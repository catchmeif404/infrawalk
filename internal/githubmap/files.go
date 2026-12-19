// Package githubmap publishes and retrieves map files in a private GitHub repository.
package githubmap

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/secrets"
	"github.com/catchmeif404/infrawalk/internal/space"
	"github.com/catchmeif404/infrawalk/internal/validate"
)

const (
	prefix   = "infrawalk/"
	maxBytes = 16 << 20
	maxFiles = 500
)

var (
	ErrInvalid = errors.New("invalid_map")
	ErrLimit   = errors.New("map_limit")
	ErrChanged = errors.New("changed")
	ErrMissing = errors.New("no_map")
)

type files map[string][]byte

func safePath(name string) bool {
	if !fs.ValidPath(name) || !lang.IsMapFile(name) || strings.ContainsAny(name, "\\:\x00\r\n") || !utf8.ValidString(name) {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if strings.HasPrefix(part, ".") {
			return false
		}
	}
	return true
}

// Do not walk a checkout, apply git filters, or include unrelated files.
// Only directories actually used by the map are eligible.
func readMap(dir string) (files, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, ErrInvalid
	}
	defer root.Close()
	out := files{}
	total := 0
	add := func(folder string) error {
		entries, err := fs.ReadDir(root.FS(), folder)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return ErrInvalid
		}
		for _, entry := range entries {
			if !lang.IsMapFile(entry.Name()) {
				continue
			}
			name := filepath.ToSlash(filepath.Join(folder, entry.Name()))
			if !safePath(name) || !entry.Type().IsRegular() {
				return ErrInvalid
			}
			info, err := entry.Info()
			if err != nil || info.Size() > int64(maxBytes-total) || len(out) >= maxFiles {
				return ErrLimit
			}
			data, err := root.ReadFile(filepath.FromSlash(name))
			if err != nil || !utf8.Valid(data) || len(secrets.Find(string(data))) > 0 {
				return ErrInvalid
			}
			total += len(data)
			if total > maxBytes {
				return ErrLimit
			}
			out[name] = data
		}
		return nil
	}
	if err := add("."); err != nil {
		return nil, err
	}
	cfg, diags := lang.Load(dir)
	if diags.HasErrors() {
		return nil, ErrInvalid
	}
	observed := filepath.ToSlash(cfg.ObservedDir)
	if !safePath(observed + "/probe.iw") {
		return nil, ErrInvalid
	}
	for _, folder := range []string{observed, space.Dir} {
		path := ""
		for _, part := range strings.Split(folder, "/") {
			path = filepath.Join(path, part)
			info, err := root.Lstat(path)
			if errors.Is(err, fs.ErrNotExist) {
				break
			}
			if err != nil || !info.IsDir() {
				return nil, ErrInvalid
			}
		}
	}
	if err := add(observed); err != nil {
		return nil, err
	}
	entries, err := fs.ReadDir(root.FS(), space.Dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, ErrInvalid
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if _, err := space.Path(dir, entry.Name()); err != nil {
			continue
		}
		if err := add(space.Dir + "/" + entry.Name()); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Materialize into an empty private directory. Never overwrite the live map.
func (f files) materialize(dir string) error {
	for name, data := range f {
		if !safePath(name) {
			return ErrInvalid
		}
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return ErrInvalid
		}
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return ErrInvalid
		}
		_, err = file.Write(data)
		if closeErr := file.Close(); err != nil || closeErr != nil {
			return ErrInvalid
		}
	}
	actual, err := readMap(dir)
	if err != nil || actual.version() != f.version() {
		return ErrInvalid
	}
	if validate.Run(dir).Diags.HasErrors() {
		return ErrInvalid
	}
	for _, s := range space.List(dir) {
		if validate.Run(filepath.Join(dir, space.Dir, s.Name)).Diags.HasErrors() {
			return ErrInvalid
		}
	}
	return nil
}

func (f files) version() string {
	names := make([]string, 0, len(f))
	for name := range f {
		names = append(names, name)
	}
	slices.Sort(names)
	h := sha256.New()
	for _, name := range names {
		fmt.Fprintf(h, "%s\x00%d\x00", name, len(f[name]))
		h.Write(f[name])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Git blob IDs let us compare without fetching every remote file.
func blobID(data []byte) string {
	h := sha1.New()
	fmt.Fprintf(h, "blob %d\x00", len(data))
	h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

type Change struct {
	Path   string `json:"path"`
	Action string `json:"action"`
	Size   int    `json:"size"`
}

func changes(local files, remote map[string]string) []Change {
	diff := []Change{}
	for path, data := range local {
		action := "add"
		if sha, ok := remote[path]; ok {
			if sha == blobID(data) {
				continue
			}
			action = "modify"
		}
		diff = append(diff, Change{path, action, len(data)})
	}
	for path := range remote {
		if _, ok := local[path]; !ok {
			diff = append(diff, Change{path, "delete", 0})
		}
	}
	slices.SortFunc(diff, func(a, b Change) int { return strings.Compare(a.Path, b.Path) })
	return diff
}
