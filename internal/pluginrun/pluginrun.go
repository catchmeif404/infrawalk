// Package pluginrun finds and runs collector plugins (executables named
// infrawalk-plugin-<type>) and turns what they print into observed files.
//
// The output is checked before anything is written: protocol version, known
// kinds and attributes, safe labels and file name parts. observed.Write then
// refuses values that look like credentials, as it does for the AWS collector.
package pluginrun

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/observed"
	"github.com/catchmeif404/infrawalk/plugin"
	"github.com/zclconf/go-cty/cty"
)

// Prefix of plugin executable names.
const Prefix = "infrawalk-plugin-"

// PathEnv lists extra directories searched before PATH.
const PathEnv = "INFRAWALK_PLUGIN_PATH"

// Limits for one plugin run.
const (
	collectTimeout  = 10 * time.Minute
	describeTimeout = 20 * time.Second
	maxOutput       = 64 << 20
)

// ErrNotFound means no executable exists for the source type.
var ErrNotFound = errors.New("plugin not found")

// Find returns the executable for a source type.
func Find(sourceType string) (string, error) {
	name := Prefix + sourceType
	for _, dir := range filepath.SplitList(os.Getenv(PathEnv)) {
		if path := executableIn(dir, name); path != "" {
			return path, nil
		}
	}
	if path, err := exec.LookPath(name); err == nil {
		return path, nil
	}
	if path := executableIn(binaryDir(), name); path != "" {
		return path, nil
	}
	return "", fmt.Errorf("%w: no executable %s in %s, PATH, or next to infrawalk; install the plugin, or remove the source %q block", ErrNotFound, name, PathEnv, sourceType)
}

func binaryDir() string {
	path, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	return filepath.Dir(path)
}

func executableIn(dir, name string) string {
	if dir == "" {
		return ""
	}
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(dir, name)
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && (runtime.GOOS == "windows" || info.Mode()&0o111 != 0) {
		return path
	}
	return ""
}

// Installed lists plugin executables by source type, using Find's precedence.
func Installed() map[string]string {
	out := map[string]string{}
	dirs := append(filepath.SplitList(os.Getenv(PathEnv)), filepath.SplitList(os.Getenv("PATH"))...)
	dirs = append(dirs, binaryDir())
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			t, ok := strings.CutPrefix(e.Name(), Prefix)
			if runtime.GOOS == "windows" {
				var windowsExecutable bool
				t, windowsExecutable = strings.CutSuffix(t, ".exe")
				if !windowsExecutable {
					continue
				}
			}
			if !ok || t == "" || out[t] != "" {
				continue
			}
			if path, err := Find(t); err == nil {
				out[t] = path
			}
		}
	}
	return out
}

// Describe runs `<plugin> describe`.
func Describe(ctx context.Context, path string) (plugin.Description, error) {
	ctx, cancel := context.WithTimeout(ctx, describeTimeout)
	defer cancel()
	out, err := run(ctx, path, plugin.CommandDescribe, nil, io.Discard)
	if err != nil {
		return plugin.Description{}, err
	}
	var d plugin.Description
	if err := json.Unmarshal(out, &d); err != nil {
		return d, fmt.Errorf("%s describe printed something that is not a description: %w", filepath.Base(path), err)
	}
	if d.Protocol != plugin.ProtocolVersion {
		return d, fmt.Errorf("%s speaks protocol %d, infrawalk speaks %d", filepath.Base(path), d.Protocol, plugin.ProtocolVersion)
	}
	return d, nil
}

// Source is one source block to collect with a plugin.
type Source struct {
	Type     string
	Name     string
	TokenEnv string
	Config   map[string]string
}

// Result is what a plugin run produced.
type Result struct {
	Account  string
	Files    []observed.File
	Warnings []string
}

// Collect runs `<plugin> collect` for src. The plugin's stderr goes to log.
func Collect(ctx context.Context, src Source, log io.Writer) (Result, error) {
	path, err := Find(src.Type)
	if err != nil {
		return Result{}, err
	}
	cfg := src.Config
	if cfg == nil {
		cfg = map[string]string{}
	}
	req, err := json.Marshal(plugin.CollectRequest{Protocol: plugin.ProtocolVersion,
		Source: plugin.Source{Name: src.Name, Config: cfg, TokenEnv: src.TokenEnv}})
	if err != nil {
		return Result{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, collectTimeout)
	defer cancel()
	out, err := run(ctx, path, plugin.CommandCollect, req, log)
	if err != nil {
		return Result{}, err
	}
	var res plugin.CollectResponse
	if err := json.Unmarshal(out, &res); err != nil {
		return Result{}, fmt.Errorf("%s collect printed something that is not a response: %w", filepath.Base(path), err)
	}
	return convert(src.Type, res)
}

func run(ctx context.Context, path, command string, stdin []byte, log io.Writer) ([]byte, error) {
	cmd := exec.CommandContext(ctx, path, command)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stdout limitedBuffer
	stdout.limit = maxOutput
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = io.MultiWriter(&stderr, log)
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if ctx.Err() != nil {
			return nil, fmt.Errorf("%s %s took too long: %w", filepath.Base(path), command, ctx.Err())
		}
		if stdout.over {
			return nil, fmt.Errorf("%s %s printed more than %d MB", filepath.Base(path), command, maxOutput>>20)
		}
		if msg != "" {
			return nil, fmt.Errorf("%s %s failed: %s", filepath.Base(path), command, msg)
		}
		return nil, fmt.Errorf("%s %s failed: %w", filepath.Base(path), command, err)
	}
	return stdout.Bytes(), nil
}

type limitedBuffer struct {
	bytes.Buffer
	limit int
	over  bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > b.limit {
		b.over = true
		return 0, errors.New("output too large")
	}
	return b.Buffer.Write(p)
}

// convert checks a response and turns it into observed files.
func convert(sourceType string, res plugin.CollectResponse) (Result, error) {
	fail := func(format string, args ...any) (Result, error) {
		return Result{}, fmt.Errorf("plugin %q: "+format, append([]any{sourceType}, args...)...)
	}
	if res.Protocol != plugin.ProtocolVersion {
		return fail("speaks protocol %d, infrawalk speaks %d", res.Protocol, plugin.ProtocolVersion)
	}
	if res.Account == "" {
		return fail("the response names no account")
	}
	if err := (observed.File{Provider: sourceType, Account: res.Account, Scope: observed.GlobalScope}).Valid(); err != nil {
		return fail("account: %v", err)
	}
	out := Result{Account: res.Account, Warnings: res.Warnings}
	labels := map[string]string{}
	for _, f := range res.Files {
		file := observed.File{Provider: sourceType, Account: res.Account, Scope: f.Scope}
		if err := file.Valid(); err != nil {
			return fail("%v", err)
		}
		for _, b := range f.Blocks {
			kind := lang.Kind(b.Kind)
			spec, ok := lang.SpecFor(kind)
			if !ok || spec.Category == lang.CategoryAnnotation {
				return fail("block kind %q is not one plugins may write (resources and connections only)", b.Kind)
			}
			if strings.TrimSpace(b.Label) == "" {
				return fail("a %s block has no label", b.Kind)
			}
			if prev, dup := labels[string(kind)+"\x00"+b.Label]; dup {
				return fail("%s %q appears twice (%s)", b.Kind, b.Label, prev)
			}
			labels[string(kind)+"\x00"+b.Label] = f.Scope
			attrs, err := convertAttrs(spec.Attrs, b.Attrs)
			if err != nil {
				return fail("%s %q: %v", b.Kind, b.Label, err)
			}
			nested, err := convertNested(spec.Nested, b.Nested)
			if err != nil {
				return fail("%s %q: %v", b.Kind, b.Label, err)
			}
			file.Blocks = append(file.Blocks, observed.Block{Kind: kind, Label: b.Label, Attrs: attrs, Nested: nested})
		}
		out.Files = append(out.Files, file)
	}
	sort.SliceStable(out.Files, func(i, j int) bool { return out.Files[i].Scope < out.Files[j].Scope })
	return out, nil
}

func convertAttrs(specs []lang.AttrSpec, in []plugin.Attr) ([]observed.Attr, error) {
	known := map[string]lang.AttrSpec{}
	for _, s := range specs {
		known[s.Name] = s
	}
	var out []observed.Attr
	seen := map[string]bool{}
	for _, a := range in {
		spec, ok := known[a.Name]
		if !ok || a.Name == lang.AttrID || a.Name == lang.AttrSystem {
			return nil, fmt.Errorf("attribute %q is not allowed here", a.Name)
		}
		if seen[a.Name] {
			return nil, fmt.Errorf("attribute %q is set twice", a.Name)
		}
		seen[a.Name] = true
		v, err := value(spec, a)
		if err != nil {
			return nil, fmt.Errorf("attribute %q: %v", a.Name, err)
		}
		out = append(out, observed.Attr{Name: a.Name, Value: v})
	}
	return out, nil
}

func convertNested(specs []lang.NestedSpec, in []plugin.Nested) ([]observed.Nested, error) {
	var out []observed.Nested
	for _, n := range in {
		var spec lang.NestedSpec
		found := false
		for _, s := range specs {
			if s.Type == n.Type {
				spec, found = s, true
			}
		}
		if !found {
			return nil, fmt.Errorf("nested block %q is not allowed here", n.Type)
		}
		attrs, err := convertAttrs(spec.Attrs, n.Attrs)
		if err != nil {
			return nil, err
		}
		children, err := convertNested(spec.Nested, n.Nested)
		if err != nil {
			return nil, err
		}
		out = append(out, observed.Nested{Type: n.Type, Attrs: attrs, Nested: children})
	}
	return out, nil
}

// value checks that the plugin's value fits the attribute type. References
// are strings (labels of other blocks), as in every observed file.
func value(spec lang.AttrSpec, a plugin.Attr) (cty.Value, error) {
	want := map[lang.AttrType]plugin.ValueType{
		lang.TypeString: plugin.TypeString, lang.TypeRef: plugin.TypeString,
		lang.TypeBool: plugin.TypeBool, lang.TypeNumber: plugin.TypeNumber,
		lang.TypeStringList: plugin.TypeList, lang.TypeRefList: plugin.TypeList,
		lang.TypeStringMap: plugin.TypeMap,
	}[spec.Type]
	if a.Type != want {
		return cty.NilVal, fmt.Errorf("is a %s, got %q", spec.Type, a.Type)
	}
	switch a.Type {
	case plugin.TypeString:
		if len(spec.Enum) > 0 && !contains(spec.Enum, a.String) {
			return cty.NilVal, fmt.Errorf("must be one of %s", strings.Join(spec.Enum, ", "))
		}
		return cty.StringVal(a.String), nil
	case plugin.TypeBool:
		return cty.BoolVal(a.Bool), nil
	case plugin.TypeNumber:
		return cty.NumberFloatVal(a.Number), nil
	case plugin.TypeList:
		if len(a.List) == 0 {
			return cty.ListValEmpty(cty.String), nil
		}
		vals := make([]cty.Value, len(a.List))
		for i, s := range a.List {
			vals[i] = cty.StringVal(s)
		}
		return cty.ListVal(vals), nil
	case plugin.TypeMap:
		if len(a.Map) == 0 {
			return cty.MapValEmpty(cty.String), nil
		}
		vals := map[string]cty.Value{}
		for k, s := range a.Map {
			vals[k] = cty.StringVal(s)
		}
		return cty.MapVal(vals), nil
	}
	return cty.NilVal, fmt.Errorf("unknown value type %q", a.Type)
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
