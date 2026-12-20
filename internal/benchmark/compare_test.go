package benchmark

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func graded(t *testing.T, opt Options) (Report, error) {
	t.Helper()
	return RunWith(exampleCandidate, exampleReference, opt)
}

func jsonOf(t *testing.T, r Report) string {
	t.Helper()
	var b bytes.Buffer
	if err := WriteJSON(&b, r); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func writeBaseline(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "base.json")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestFingerprintStableAndTopologyOnly(t *testing.T) {
	a, b := Fingerprint(load(t, exampleReference)), Fingerprint(load(t, exampleReference))
	if a != b || !strings.HasPrefix(a, "v1:") || len(a) != 3+64 {
		t.Fatalf("fingerprint = %q", a)
	}
	files := func(title, to string) map[string]string {
		return map[string]string{"a.iw": base + "service \"a\" {\n  id = \"a\"\n  title = \"" + title + "\"\n  cluster = \"cl-1\"\n}\n" +
			"service \"b\" {\n  id = \"b\"\n  cluster = \"cl-1\"\n}\nconnection \"c\" {\n  from = \"a\"\n  to = \"" + to + "\"\n  kind = \"http\"\n}\n"}
	}
	same1 := Fingerprint(load(t, write(t, files("one", "b"))))
	same2 := Fingerprint(load(t, write(t, files("two", "b"))))
	if same1 != same2 {
		t.Error("title changed the fingerprint")
	}
	if rev := Fingerprint(load(t, write(t, files("one", "a")))); rev == same1 {
		t.Error("edge change kept the fingerprint")
	}
}

func TestJSONHasVersionAndFingerprint(t *testing.T) {
	rep, err := graded(t, Options{Version: "1.2.3"})
	if err != nil {
		t.Fatal(err)
	}
	out := jsonOf(t, rep)
	for _, want := range []string{`"cli_version": "1.2.3"`, `"reference_fingerprint": "v1:`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(out, `"comparison"`) {
		t.Error("comparison without baseline")
	}
	rep, _ = graded(t, Options{})
	if strings.Contains(jsonOf(t, rep), "cli_version") {
		t.Error("version written when unknown")
	}
	plain, _ := Run(exampleCandidate, "")
	if strings.Contains(jsonOf(t, plain), "reference_fingerprint") {
		t.Error("fingerprint without reference")
	}
}

func TestCompareAgainstOwnOutputIsZero(t *testing.T) {
	rep, _ := graded(t, Options{})
	cmp, err := graded(t, Options{BaselinePath: writeBaseline(t, jsonOf(t, rep))})
	if err != nil {
		t.Fatal(err)
	}
	if !cmp.Compared {
		t.Fatal("not compared")
	}
	for _, d := range []Delta{cmp.Comparison.Coverage, cmp.Comparison.ConnF1, cmp.Comparison.Placement, cmp.Comparison.ImpactF1} {
		if p, ok := d.Points(); !ok || p != 0 {
			t.Errorf("delta = %v %v", p, ok)
		}
	}
	var b bytes.Buffer
	if err := WriteText(&b, cmp); err != nil || !strings.Contains(b.String(), "+0.0 pp") {
		t.Errorf("text: %v\n%s", err, b.String())
	}
}

func TestDeltaSemantics(t *testing.T) {
	d := Delta{Ratio{1, 2}, Ratio{3, 4}}
	if p, ok := d.Points(); !ok || math.Abs(p-25) > 1e-9 {
		t.Errorf("points = %v", p)
	}
	if got := (Delta{Ratio{3, 4}, Ratio{1, 2}}).String(); got != "-25.0 pp" {
		t.Errorf("got %s", got)
	}
	for _, d := range []Delta{{Ratio{0, 0}, Ratio{1, 2}}, {Ratio{1, 2}, Ratio{0, 0}}, {}} {
		if _, ok := d.Points(); ok || d.String() != "N/A" {
			t.Errorf("null not preserved: %+v", d)
		}
		b, _ := json.Marshal(d)
		if !strings.Contains(string(b), `"delta_pp":null`) {
			t.Errorf("json = %s", b)
		}
	}
}

func TestBaselineMismatchAndMalformed(t *testing.T) {
	rep, _ := graded(t, Options{})
	good := jsonOf(t, rep)
	other := strings.Replace(good, `"reference_fingerprint": "v1:`, `"reference_fingerprint": "v1:00`, 1)
	cases := map[string]struct {
		body   string
		reason BaselineReason
	}{
		"mismatch":    {other, BaselineMismatch},
		"not json":    {"secret-token-123", BaselineMalformed},
		"ungraded":    {`{"graded":false,"accuracy":null}`, BaselineMalformed},
		"no print":    {strings.Replace(good, "reference_fingerprint", "x", 1), BaselineMalformed},
		"bad ratio":   {strings.Replace(good, `"den": 0`, `"den": -1`, 1) + "x", BaselineMalformed},
		"trailing":    {good + "{}", BaselineMalformed},
		"no accuracy": {`{"graded":true,"reference_fingerprint":"v1:ab","accuracy":{}}`, BaselineMalformed},
	}
	for name, tc := range cases {
		_, err := graded(t, Options{BaselinePath: writeBaseline(t, tc.body)})
		var be *BaselineError
		if !errors.As(err, &be) || be.Reason != tc.reason {
			t.Errorf("%s: err = %v", name, err)
			continue
		}
		if strings.Contains(err.Error(), "secret-token") || strings.Contains(err.Error(), os.TempDir()) {
			t.Errorf("%s: message leaks: %v", name, err)
		}
	}
	_, err := graded(t, Options{BaselinePath: filepath.Join(t.TempDir(), "nope.json")})
	var be *BaselineError
	if !errors.As(err, &be) || be.Reason != BaselineUnreadable {
		t.Errorf("missing file: %v", err)
	}
}

func TestBaselineKeepsNulls(t *testing.T) {
	// A reference without connections has no connection precision (den 0).
	files := map[string]string{"a.iw": base}
	dir := write(t, files)
	rep, err := RunWith(dir, dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	out := jsonOf(t, rep)
	if !strings.Contains(out, `"value": null`) && !strings.Contains(out, `"value":null`) {
		t.Fatalf("expected a null value:\n%s", out)
	}
	cmp, err := RunWith(dir, dir, Options{BaselinePath: writeBaseline(t, out)})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cmp.Comparison.ConnF1.Points(); ok {
		t.Error("null delta became a number")
	}
	if !strings.Contains(jsonOf(t, cmp), `"delta_pp":null`) && !strings.Contains(jsonOf(t, cmp), `"delta_pp": null`) {
		t.Error("delta_pp null missing")
	}
}
