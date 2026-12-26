package main

import (
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestArchiveLifecycle(t *testing.T) {
	a := fixture(t)
	a.sessions["id"] = session{"ok", time.Now().Add(time.Hour), true}
	const id = "20261226T120000Z-abcdef123456"
	path := filepath.Join(a.root, archiveDir, id, "test")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(path, 0700))
	must(os.WriteFile(filepath.Join(path, ".env"), []byte("secret contents"), 0600))
	safe := filepath.Join(t.TempDir(), "outside")
	must(os.WriteFile(safe, []byte("saved"), 0600))
	must(os.Symlink(safe, filepath.Join(path, "link")))
	const api = "/api/archive"
	const form = "csrf=ok&password=secret&id=" + id + "&name=test&action="
	a.request(t, api, "", "", "", 401)
	w := a.request(t, api, "", "id", "", 200)
	if !strings.Contains(w.Body.String(), id) || strings.Contains(w.Body.String(), "secret contents") {
		t.Fatal(w.Body.String())
	}
	a.request(t, api, "action=purge", "id", "", 403)
	a.request(t, api, strings.Replace(form, id, "../test", 1)+"purge", "id", "", 409)
	a.request(t, api, form+"restore", "id", "", 204)
	target := filepath.Join(a.root, "test")
	if _, err := os.Stat(filepath.Join(target, ".env")); err != nil {
		t.Fatal(err)
	}
	must(os.MkdirAll(path, 0700))
	a.request(t, api, form+"restore", "id", "", 409)
	must(os.Symlink(safe, filepath.Join(path, "link")))
	a.request(t, api, strings.Replace(form, "secret", "bad", 1)+"purge", "id", "", 400)
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	a.retry = map[string]time.Time{}
	a.request(t, api, form+"purge", "id", "", 204)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("entry remains")
	}
	for _, p := range []string{safe, filepath.Join(target, ".env")} {
		_, err := os.Stat(p)
		must(err)
	}
}

func TestCancelOperation(t *testing.T) {
	a := fixture(t)
	a.sessions["id"] = session{"ok", time.Now().Add(time.Hour), true}
	a.timeout = time.Minute
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	script := "#!/bin/sh\necho started > \"$PATH/started\"\n/bin/sleep 30\n"
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		req := httptest.NewRequest("POST", "/api/run", strings.NewReader("action=cache"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		a.run(w, req)
	}()
	deadline := time.Now().Add(4 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(bin, "started")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("command did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	a.mu.Lock()
	id := a.active.id
	a.mu.Unlock()
	a.request(t, "/api/cancel", "id="+id, "id", "", 403)
	a.request(t, "/api/cancel", "csrf=ok&id=old", "id", "", 409)
	a.request(t, "/api/cancel", "csrf=ok&id="+id, "id", "", 204)
	select {
	case <-finished:
		if !strings.Contains(w.Body.String(), "event: cancelled") || !a.busy.TryLock() {
			t.Fatal(w.Body.String())
		}
		a.busy.Unlock()
	case <-time.After(4 * time.Second):
		t.Fatal("command not cancelled")
	}
	a.request(t, "/api/cancel", "csrf=ok&id="+id, "id", "", 409)
}

func TestProxyHelper(t *testing.T) {
	path := filepath.Join(t.TempDir(), "daemon.json")
	old := []byte("{\"debug\":true}")
	if err := os.WriteFile(path, old, 0600); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("failure")
	h := &proxyHelper{path: path, validate: func(string) error { return failure }}
	call := func(method, data string, want int) {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, "/proxy", strings.NewReader(data)))
		if w.Code != want || strings.Contains(w.Body.String(), "private") {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	call("POST", "{\"debug\":\"false\"}", 400)
	call("POST", "{\"http-proxy\":\"file:///tmp/x\"}", 400)
	data := "{\"https-proxy\":\"http://test:private@localhost:3128\"}"
	call("POST", data, 422)
	if b, _ := os.ReadFile(path); string(b) != string(old) {
		t.Fatal("invalid configuration written")
	}
	h.validate = func(string) error { return nil }
	attempts := 0
	h.restart = func() error {
		attempts++
		if attempts == 1 {
			return failure
		}
		return nil
	}
	call("POST", data, 202)
	call("GET", "", 200)
	call("POST", data, 409)
	b, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(b), "\"debug\": true") || !strings.Contains(string(b), "private") {
		t.Fatal("incomplete merge")
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		h.mu.Lock()
		status := h.state
		h.mu.Unlock()
		if status == "rolled_back" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(status)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if b, _ := os.ReadFile(path); string(b) != string(old) {
		t.Fatal("rollback failed")
	}
}
