package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestDemo(t *testing.T) {
	t.Chdir(t.TempDir())
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	r, w := io.Pipe()
	defer r.Close()
	cmd := newDemoCmd()
	cmd.SetArgs([]string{"--no-open"})
	cmd.SetErr(w)
	done := make(chan error, 1)
	go func() {
		err := cmd.ExecuteContext(ctx)
		w.CloseWithError(err)
		done <- err
	}()
	line, err := bufio.NewReader(r).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(line, "infrawalk: demo at http://127.0.0.1:") {
		t.Fatal(line)
	}
	url := strings.Fields(line)[3]
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url+"api/scene", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var scene struct {
		Editable bool
		Spaces   []json.RawMessage
	}
	if err := json.NewDecoder(res.Body).Decode(&scene); err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != 200 || scene.Editable || len(scene.Spaces) == 0 {
		t.Fatalf("status=%d editable=%t spaces=%d", res.StatusCode, scene.Editable, len(scene.Spaces))
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
