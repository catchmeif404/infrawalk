// Package configinfer reads explicitly named local app config files and
// proposes connections to resources already on the map. It never executes
// anything, reads no environment, and keeps no config content in its output.
package configinfer

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
)

// SkipReason says why a named file was not read.
type SkipReason string

const (
	SkipSymlink    SkipReason = "symlink"
	SkipNotRegular SkipReason = "not_regular"
	SkipTooLarge   SkipReason = "too_large"
	SkipEnv        SkipReason = "env_file"
	SkipExtension  SkipReason = "unsupported_extension"
	SkipUnreadable SkipReason = "unreadable"
	SkipParse      SkipReason = "parse_error"
)

const (
	maxFileBytes = 256 << 10
	maxDepth     = 32
	maxNodes     = 20000
)

// rawValue is one allowlisted config value. Conflict is set when the file
// gives the same key two different values (for example two profiles).
type rawValue struct {
	Cat      category
	Value    string
	Conflict bool
}

// readConfig loads one file and returns only the allowlisted values.
func readConfig(path string) ([]rawValue, SkipReason, bool) {
	base := strings.ToLower(filepath.Base(path))
	if strings.HasPrefix(base, ".env") || strings.Contains(base, ".env.") || strings.TrimSuffix(base, filepath.Ext(base)) == "env" {
		return nil, SkipEnv, false
	}
	ext := filepath.Ext(base)
	switch ext {
	case ".yaml", ".yml", ".properties", ".json":
	default:
		return nil, SkipExtension, false
	}
	li, err := os.Lstat(path)
	if err != nil {
		return nil, SkipUnreadable, false
	}
	if li.Mode()&os.ModeSymlink != 0 {
		return nil, SkipSymlink, false
	}
	if !li.Mode().IsRegular() {
		return nil, SkipNotRegular, false
	}
	if li.Size() > maxFileBytes {
		return nil, SkipTooLarge, false
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, SkipUnreadable, false
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !os.SameFile(li, fi) || !fi.Mode().IsRegular() {
		return nil, SkipNotRegular, false
	}
	data, err := io.ReadAll(io.LimitReader(f, maxFileBytes+1))
	if err != nil {
		return nil, SkipUnreadable, false
	}
	if len(data) > maxFileBytes {
		return nil, SkipTooLarge, false
	}
	if ext == ".json" && !json.Valid(data) {
		return nil, SkipParse, false
	}
	c := &collector{vals: map[string]*rawValue{}}
	if ext == ".properties" {
		parseProperties(data, c)
	} else if err := parseYAML(data, c); err != nil {
		return nil, SkipParse, false
	}
	return c.sorted(), "", true
}

type collector struct {
	vals  map[string]*rawValue
	nodes int
	order []string
}

// add keeps the value only when the normalized key is on the allowlist.
func (c *collector) add(key, value string) {
	cat, ok := allowedKeys[key]
	if !ok {
		return
	}
	if old, dup := c.vals[key]; dup {
		if old.Value != value {
			old.Conflict = true
		}
		return
	}
	c.vals[key] = &rawValue{Cat: cat, Value: value}
	c.order = append(c.order, key)
}

func (c *collector) sorted() []rawValue {
	out := make([]rawValue, 0, len(c.order))
	for _, k := range c.order {
		out = append(out, *c.vals[k])
	}
	return out
}

// normSegment applies relaxed binding: lower case, no '-' or '_'.
func normSegment(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "-", "")
	return strings.ReplaceAll(s, "_", "")
}

func normKey(key string) string {
	parts := strings.Split(key, ".")
	for i, p := range parts {
		parts[i] = normSegment(p)
	}
	return strings.Join(parts, ".")
}

func parseYAML(data []byte, c *collector) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		walk(&doc, "", 0, c)
	}
}

// walk flattens a YAML tree into dotted keys. Aliases are not followed.
func walk(n *yaml.Node, prefix string, depth int, c *collector) {
	c.nodes++
	if n == nil || depth > maxDepth || c.nodes > maxNodes {
		return
	}
	switch n.Kind {
	case yaml.DocumentNode:
		for _, ch := range n.Content {
			walk(ch, prefix, depth+1, c)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := n.Content[i]
			if k.Kind != yaml.ScalarNode || k.Value == "<<" {
				continue
			}
			// A dotted key in YAML/JSON is treated like a properties key.
			seg := normKey(k.Value)
			if prefix != "" {
				seg = prefix + "." + seg
			}
			walk(n.Content[i+1], seg, depth+1, c)
		}
	case yaml.SequenceNode:
		// Lists are never allowlisted; they are skipped.
	case yaml.ScalarNode:
		if n.Tag == "!!null" || prefix == "" {
			return
		}
		c.add(prefix, n.Value)
	}
}

func parseProperties(data []byte, c *collector) {
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64<<10), maxFileBytes)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' || line[0] == '!' {
			continue
		}
		i := strings.IndexAny(line, "=:")
		if i <= 0 {
			continue
		}
		c.nodes++
		if c.nodes > maxNodes {
			return
		}
		c.add(normKey(line[:i]), strings.TrimSpace(line[i+1:]))
	}
}
