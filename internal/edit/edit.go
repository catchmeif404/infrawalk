// Package edit changes hand-written *.iw files safely, for the MCP server.
//
// Every edit keeps comments and formatting (hclwrite), refuses values that look
// like credentials, never touches observed files, and is checked by validate
// after writing: if the edit adds an error, the file is put back as it was.
package edit

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/catchmeif404/infrawalk/internal/lang"
	"github.com/catchmeif404/infrawalk/internal/secrets"
	"github.com/catchmeif404/infrawalk/internal/validate"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/hashicorp/hcl/v2/hclwrite"
)

// DefaultFile receives new blocks when the caller names no file.
const DefaultFile = "annotations" + lang.FileSuffix

// fileNamePattern is what a caller may name a new file: a plain name in the
// config directory, never a path.
var fileStemPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// firstAttrs are written first, in this order, when a block is created.
var firstAttrs = []string{lang.AttrID, lang.AttrTitle, lang.AttrSystem, lang.AttrRes, lang.AttrFrom, lang.AttrTo, lang.AttrKind, lang.AttrVia}

// Upsert describes a block to create or change.
type Upsert struct {
	BlockType string
	Labels    []string
	// Target puts the block inside target "<Target>" {}.
	Target string
	// Set maps attribute names to HCL expressions, written as text:
	// `"Store API"`, `system.store`, `true`, `["a", "b"]`.
	Set map[string]string
	// Unset lists attributes to remove.
	Unset []string
	// File is used when the block does not exist yet; default DefaultFile.
	File string
}

// Result says what happened.
type Result struct {
	File    string `json:"file"`
	Created bool   `json:"created"`
	Removed bool   `json:"removed,omitempty"`
}

// ErrRejected wraps validation errors that made an edit roll back.
var ErrRejected = errors.New("edit rejected")

// ErrChanged means the file changed on disk between reading and writing it.
var ErrChanged = errors.New("file changed")

type located struct {
	path string
	// src is the file as read, to notice a write by someone else before ours.
	src     []byte
	existed bool
	// removed is set when the edit took block out of body.
	removed bool
	file    *hclwrite.File
	body    *hclwrite.Body // body that holds the block (file body or target body)
	block   *hclwrite.Block
}

// Apply creates or updates the block described by u in dir.
func Apply(dir string, u Upsert) (Result, error) {
	if err := checkBlockType(u.BlockType, u.Target != ""); err != nil {
		return Result{}, err
	}
	exprs := map[string]hclwrite.Tokens{}
	for name, text := range u.Set {
		if !hclsyntax.ValidIdentifier(name) {
			return Result{}, fmt.Errorf("%q is not an attribute name", name)
		}
		if found := secrets.Find(text); len(found) > 0 {
			return Result{}, fmt.Errorf("refusing to write %s: the value looks like a %s; infrawalk files keep names only", name, found[0].Rule)
		}
		toks, err := exprTokens(text)
		if err != nil {
			return Result{}, fmt.Errorf("%s: %w", name, err)
		}
		exprs[name] = toks
	}

	loc, found, err := find(dir, u.BlockType, u.Labels, u.Target)
	if err != nil {
		return Result{}, err
	}
	res := Result{}
	switch {
	case !found && loc.body != nil:
		// The target exists in some file: add the block to it there.
		if len(loc.body.Blocks()) > 0 || len(loc.body.Attributes()) > 0 {
			loc.body.AppendNewline()
		}
		loc.block = loc.body.AppendNewBlock(u.BlockType, u.Labels)
		res.Created = true
	case !found:
		name := u.File
		if name == "" {
			name = DefaultFile
		}
		stem, ok := lang.SplitMapFilename(name)
		if !ok || !fileStemPattern.MatchString(stem) {
			return Result{}, fmt.Errorf("file %q must be a plain name like %q", name, DefaultFile)
		}
		if strings.HasSuffix(name, lang.LegacyFileSuffix) {
			if _, err := os.Lstat(filepath.Join(dir, name)); os.IsNotExist(err) {
				name = stem + lang.FileSuffix
			} else if err != nil {
				return Result{}, err
			}
		}
		if loc, err = open(filepath.Join(dir, name)); err != nil {
			return Result{}, err
		}
		if u.Target != "" {
			loc.body = targetBody(loc.file.Body(), u.Target)
		} else {
			loc.body = loc.file.Body()
		}
		if len(loc.body.Blocks()) > 0 || len(loc.body.Attributes()) > 0 {
			loc.body.AppendNewline()
		}
		loc.block = loc.body.AppendNewBlock(u.BlockType, u.Labels)
		res.Created = true
	}
	res.File = filepath.Base(loc.path)

	body := loc.block.Body()
	for _, name := range orderedNames(u.Set) {
		body.SetAttributeRaw(name, exprs[name])
	}
	for _, name := range u.Unset {
		body.RemoveAttribute(name)
	}
	return res, commit(dir, loc)
}

// Remove deletes a block from the hand-written files.
func Remove(dir, blockType string, labels []string, target string) (Result, error) {
	if err := checkBlockType(blockType, target != ""); err != nil {
		return Result{}, err
	}
	loc, found, err := find(dir, blockType, labels, target)
	if err != nil {
		return Result{}, err
	}
	if !found {
		return Result{}, fmt.Errorf("no %s %s in the hand-written files", blockType, quoteLabels(labels))
	}
	loc.body.RemoveBlock(loc.block)
	loc.removed = true
	return Result{File: filepath.Base(loc.path), Removed: true}, commit(dir, loc)
}

func checkBlockType(t string, inTarget bool) error {
	if t == lang.BlockMove || t == lang.BlockTarget || t == lang.BlockSource || t == lang.BlockInfrawalk {
		if inTarget && t != lang.BlockMove {
			return fmt.Errorf("%s blocks cannot be inside a target", t)
		}
		return nil
	}
	spec, ok := lang.SpecFor(lang.Kind(t))
	if !ok {
		return fmt.Errorf("unknown block type %q", t)
	}
	if inTarget && spec.Category == lang.CategoryAnnotation {
		return fmt.Errorf("%s blocks cannot be inside a target", t)
	}
	return nil
}

func exprTokens(text string) (hclwrite.Tokens, error) {
	if _, diags := hclsyntax.ParseExpression([]byte(text), "value", hcl.InitialPos); diags.HasErrors() {
		return nil, fmt.Errorf("not a valid HCL expression: %s (strings need quotes, like \"%s\")", diags[0].Summary, strings.Trim(text, `"`))
	}
	f, diags := hclwrite.ParseConfig([]byte("v = "+text+"\n"), "value", hcl.InitialPos)
	if diags.HasErrors() {
		return nil, fmt.Errorf("not a valid HCL expression: %s", diags[0].Summary)
	}
	return f.Body().GetAttribute("v").Expr().BuildTokens(nil), nil
}

func orderedNames(set map[string]string) []string {
	var out []string
	seen := map[string]bool{}
	for _, n := range firstAttrs {
		if _, ok := set[n]; ok {
			out = append(out, n)
			seen[n] = true
		}
	}
	var rest []string
	for n := range set {
		if !seen[n] {
			rest = append(rest, n)
		}
	}
	sort.Strings(rest)
	return append(out, rest...)
}

// find looks for the block in the map directory, including legacy files.
func find(dir, blockType string, labels []string, target string) (located, bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return located{}, false, err
	}
	var targetLoc located
	targetFound := false
	for _, e := range entries {
		if e.IsDir() || !lang.IsMapFile(e.Name()) {
			continue
		}
		loc, err := open(filepath.Join(dir, e.Name()))
		if err != nil {
			return located{}, false, err
		}
		body := loc.file.Body()
		if target != "" {
			tb := body.FirstMatchingBlock(lang.BlockTarget, []string{target})
			if tb == nil {
				continue
			}
			if !targetFound {
				targetLoc, targetFound = loc, true
				targetLoc.body = tb.Body()
			}
			body = tb.Body()
		}
		for _, b := range body.Blocks() {
			if b.Type() == blockType && sameLabels(b.Labels(), labels) && blockType != lang.BlockMove {
				loc.body, loc.block = body, b
				return loc, true, nil
			}
		}
	}
	if targetFound {
		// The target exists: a new block goes into the file that holds it.
		return targetLoc, false, nil
	}
	return located{}, false, nil
}

func sameLabels(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func targetBody(file *hclwrite.Body, name string) *hclwrite.Body {
	if b := file.FirstMatchingBlock(lang.BlockTarget, []string{name}); b != nil {
		return b.Body()
	}
	if len(file.Blocks()) > 0 {
		file.AppendNewline()
	}
	return file.AppendNewBlock(lang.BlockTarget, []string{name}).Body()
}

func open(path string) (located, error) {
	src, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return located{}, err
	}
	f, diags := hclwrite.ParseConfig(src, path, hcl.InitialPos)
	if diags.HasErrors() {
		return located{}, fmt.Errorf("%s has syntax errors; fix them first: %s", filepath.Base(path), diags.Error())
	}
	return located{path: path, file: f, src: src, existed: err == nil}, nil
}

// commit writes the edited file, validates dir, and restores the old file if
// the edit added an error.
func commit(dir string, loc located) error {
	before := errorSet(validate.Run(dir).Diags)
	old, readErr := os.ReadFile(loc.path)
	existed := readErr == nil
	if existed != loc.existed || !bytes.Equal(old, loc.src) {
		return fmt.Errorf("%w: %s changed while this edit was being made; nothing was written", ErrChanged, filepath.Base(loc.path))
	}
	out := spliceEdit(loc)
	if err := writeAtomic(loc.path, out); err != nil {
		return err
	}
	var added []string
	after := validate.Run(dir)
	for _, d := range after.Diags {
		if d.Severity == hcl.DiagError && before[diagKey(d)] == 0 {
			added = append(added, diagText(dir, d))
		} else if d.Severity == hcl.DiagError {
			before[diagKey(d)]--
		}
	}
	if len(added) == 0 {
		return nil
	}
	if existed {
		_ = writeAtomic(loc.path, old)
	} else {
		_ = os.Remove(loc.path)
	}
	return fmt.Errorf("%w, the file was left unchanged:\n%s", ErrRejected, strings.Join(added, "\n"))
}

func writeAtomic(path string, data []byte) error {
	tmp := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func diagKey(d *hcl.Diagnostic) string { return d.Summary + "\x00" + d.Detail }

func errorSet(diags hcl.Diagnostics) map[string]int {
	out := map[string]int{}
	for _, d := range diags {
		if d.Severity == hcl.DiagError {
			out[diagKey(d)]++
		}
	}
	return out
}

func diagText(dir string, d *hcl.Diagnostic) string {
	var b bytes.Buffer
	if d.Subject != nil {
		name := d.Subject.Filename
		if rel, err := filepath.Rel(dir, name); err == nil {
			name = rel
		}
		fmt.Fprintf(&b, "%s:%d: ", name, d.Subject.Start.Line)
	}
	fmt.Fprintf(&b, "%s: %s", d.Summary, d.Detail)
	return b.String()
}

func quoteLabels(labels []string) string {
	q := make([]string, len(labels))
	for i, l := range labels {
		q[i] = fmt.Sprintf("%q", l)
	}
	return strings.Join(q, " ")
}

// spliceEdit writes the edited file as the original bytes with only the
// changed top-level block replaced by its formatted text (or taken out, or
// added at the end). hclwrite lines up the whole file when it reads it, so
// writing its output would realign every block; this keeps git diff to the
// edit. When a block cannot be matched, the whole formatted file is used.
func spliceEdit(loc located) []byte {
	formatted := hclwrite.Format(loc.file.Bytes())
	blk := outerBlock(loc)
	if blk == nil || len(bytes.TrimSpace(loc.src)) == 0 {
		return formatted
	}
	src := loc.src
	typ, labels := blk.Type(), blk.Labels()
	oldStart, oldEnd, inOld := blockRange(src, typ, labels)
	if loc.removed && blk == loc.block {
		if !inOld {
			return formatted
		}
		end := oldEnd
		if end < len(src) && src[end] == '\n' {
			end++
		}
		start := oldStart
		if bytes.HasSuffix(src[:start], []byte("\n\n")) {
			start--
		}
		return append(append([]byte{}, src[:start]...), src[end:]...)
	}
	newStart, newEnd, inNew := blockRange(formatted, typ, labels)
	if !inNew {
		return formatted
	}
	text := formatted[newStart:newEnd]
	if inOld {
		out := append([]byte{}, src[:oldStart]...)
		out = append(out, text...)
		return append(out, src[oldEnd:]...)
	}
	out := append(bytes.TrimRight(append([]byte{}, src...), "\n"), '\n', '\n')
	out = append(out, text...)
	return append(out, '\n')
}

// blockRange finds the top-level block typ "labels…" in src and returns its
// byte range, from the type keyword to the closing brace.
func blockRange(src []byte, typ string, labels []string) (int, int, bool) {
	f, diags := hclsyntax.ParseConfig(src, "edit", hcl.InitialPos)
	if diags.HasErrors() {
		return 0, 0, false
	}
	body, ok := f.Body.(*hclsyntax.Body)
	if !ok {
		return 0, 0, false
	}
	for _, b := range body.Blocks {
		if b.Type == typ && sameLabels(b.Labels, labels) {
			return b.TypeRange.Start.Byte, b.CloseBraceRange.End.Byte, true
		}
	}
	return 0, 0, false
}

// outerBlock is what to line up after an edit: the edited block, or the
// target that holds it (a block new inside a target has no indentation yet).
func outerBlock(loc located) *hclwrite.Block {
	if loc.body == nil || loc.body == loc.file.Body() {
		return loc.block
	}
	for _, tb := range loc.file.Body().Blocks() {
		if tb.Body() == loc.body {
			return tb
		}
	}
	return loc.block
}
