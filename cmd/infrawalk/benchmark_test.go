package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	benchCandidate = "../../examples/benchmark/candidate"
	benchReference = "../../examples/benchmark/reference"
)

func runBenchmark(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	var out, errOut bytes.Buffer
	cmd := newBenchmarkCmd()
	cmd.SilenceUsage, cmd.SilenceErrors = true, true // as the root command does
	cmd.SetArgs(args)
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	err = cmd.Execute()
	return out.String(), errOut.String(), err
}

func TestBenchmarkJSON(t *testing.T) {
	out, _, err := runBenchmark(t, benchCandidate, "--reference", benchReference, "--format", "json")
	if err != nil {
		t.Fatal(err)
	}
	var rep struct {
		Graded   bool                       `json:"graded"`
		Accuracy map[string]json.RawMessage `json:"accuracy"`
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	if !rep.Graded || len(rep.Accuracy) != 4 {
		t.Errorf("graded=%v accuracy keys=%d", rep.Graded, len(rep.Accuracy))
	}
}

func TestBenchmarkTextWithoutReference(t *testing.T) {
	out, _, err := runBenchmark(t, benchReference)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "not graded") || strings.Contains(out, "precision") {
		t.Errorf("unexpected output:\n%s", out)
	}
}

func TestBenchmarkPercentText(t *testing.T) {
	out, _, err := runBenchmark(t, benchCandidate, "--reference", benchReference)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"= 90.0%", "missing 0 (estimate, lower bound)"} {
		if !strings.Contains(out, want) {
			t.Errorf("text lacks %q:\n%s", want, out)
		}
	}
}

func TestBenchmarkUngradableCandidate(t *testing.T) {
	cand := t.TempDir()
	files := map[string]string{
		"observed/a.iw": "account \"111122223333\" {}\nvpc \"vpc-1\" {\n  account = \"111122223333\"\n}\n" +
			"cluster \"cl-1\" {\n  vpc = \"vpc-1\"\n}\nservice \"s1\" {\n  cluster = \"cl-1\"\n}\n" +
			"connection \"c\" {\n  from = \"s1\"\n  to = \"manual-svc\"\n  kind = \"http\"\n  via = \"env\"\n}\n",
		"main.iw": "infrawalk {}\nservice \"m\" {\n  id = \"manual-svc\"\n  cluster = \"cl-1\"\n}\n",
	}
	for name, body := range files {
		path := filepath.Join(cand, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// Without a reference the diagnostic still works.
	if _, _, err := runBenchmark(t, cand); err != nil {
		t.Fatal(err)
	}
	out, errOut, err := runBenchmark(t, cand, "--reference", benchReference)
	var code exitCode
	if !errors.As(err, &code) || code != exitInvalid || out != "" {
		t.Fatalf("err = %v, stdout = %q", err, out)
	}
	if strings.Contains(errOut, "manual-svc") || strings.Contains(errOut, cand) {
		t.Errorf("message echoes input: %s", errOut)
	}
}

func TestBenchmarkFailures(t *testing.T) {
	bad := t.TempDir()
	if err := os.WriteFile(filepath.Join(bad, "a.iw"), []byte("service \"x\" {\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(t.TempDir(), "missing-dir")
	for _, tc := range []struct {
		name    string
		args    []string
		invalid bool // exit 1 (invalid map); otherwise a usage error (64)
	}{
		{"bad map", []string{bad}, true},
		{"missing map", []string{missing}, true},
		{"bad reference", []string{benchCandidate, "--reference", bad}, true},
		{"missing reference", []string{benchCandidate, "--reference", missing}, true},
		{"unknown format", []string{benchCandidate, "--format", "yaml"}, false},
		{"empty reference", []string{benchCandidate, "--reference", ""}, false},
		{"too many args", []string{benchCandidate, benchReference}, false},
	} {
		out, errOut, err := runBenchmark(t, tc.args...)
		if err == nil {
			t.Errorf("%s: no error", tc.name)
			continue
		}
		var code exitCode
		if got := errors.As(err, &code); got != tc.invalid || (got && code != exitInvalid) {
			t.Errorf("%s: err = %v", tc.name, err)
		}
		if out != "" {
			t.Errorf("%s: wrote to stdout: %q", tc.name, out)
		}
		msg := errOut + err.Error()
		for _, leak := range []string{bad, missing, "yaml"} {
			if strings.Contains(msg, leak) {
				t.Errorf("%s: message echoes %q: %s", tc.name, leak, msg)
			}
		}
		if tc.invalid && !strings.HasPrefix(errOut, "Error: ") {
			t.Errorf("%s: no error line in %q", tc.name, errOut)
		}
	}
}

func TestBenchmarkBaseline(t *testing.T) {
	out, _, err := runBenchmark(t, benchCandidate, "--reference", benchReference, "--format", "json")
	if err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(t.TempDir(), "base.json")
	if err := os.WriteFile(base, []byte(out), 0o600); err != nil {
		t.Fatal(err)
	}
	text, _, err := runBenchmark(t, benchCandidate, "--reference", benchReference, "--baseline", base)
	if err != nil || !strings.Contains(text, "Change from baseline") || !strings.Contains(text, "+0.0 pp") {
		t.Fatalf("err = %v\n%s", err, text)
	}

	// A different reference is rejected without echoing paths or contents.
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "a.iw"), []byte("account \"111122223333\" {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(t.TempDir(), "junk-secret.json")
	if err := os.WriteFile(bad, []byte("hunter2"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string][]string{
		"mismatch":  {other, "--reference", other, "--baseline", base},
		"malformed": {benchCandidate, "--reference", benchReference, "--baseline", bad},
		"missing":   {benchCandidate, "--reference", benchReference, "--baseline", base + ".none"},
	} {
		o, errOut, err := runBenchmark(t, args...)
		var code exitCode
		if !errors.As(err, &code) || code != exitInvalid || o != "" || !strings.HasPrefix(errOut, "Error: baseline ") {
			t.Errorf("%s: err = %v out=%q errOut=%q", name, err, o, errOut)
		}
		for _, leak := range []string{"hunter2", "junk-secret", base} {
			if strings.Contains(errOut, leak) {
				t.Errorf("%s: leaks %q", name, leak)
			}
		}
	}
	// Usage: baseline needs a reference.
	if _, _, err := runBenchmark(t, benchCandidate, "--baseline", base); err == nil {
		t.Error("baseline without reference accepted")
	} else if errors.As(err, new(exitCode)) {
		t.Errorf("want usage error, got %v", err)
	}
}
