package main

import (
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCreateStack(t *testing.T) {
	a := &app{root: t.TempDir(), self: "protected", timeout: 5 * time.Second}
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	fake := `#!/bin/sh
if [ "$1" = ps ]; then
  case "$4" in *=taken) echo occupied;; esac
  exit 0
fi
if [ "$4" = config ]; then
  case "$3" in
    */invalid/*) echo "bad private-value" >&2; exit 1;;
    */alias/*) echo '{"name":"protected"}';;
    *) dir=${3%/*}; echo "{\"name\":\"${dir##*/}\"}";;
  esac
  exit 0
fi
if [ "$6" = up ] && [ "$7" = -d ]; then
  if [ "$5" = broken ]; then exit 9; fi
  echo "started"
  exit 0
fi
exit 2
`
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	yaml := "services:\n  web:\n    image: nginx\n"
	send := func(name string, start string, want int) string {
		form := url.Values{"name": {name}, "text": {yaml}, "env": {"KEY=private-value\n"}, "start": {start}}
		r := httptest.NewRequest("POST", "/api/create", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		a.create(w, r)
		out := w.Body.String()
		if w.Code != want || strings.Contains(out, "private-value") {
			t.Fatalf("%s got %d: %s", name, w.Code, out)
		}
		return out
	}
	for _, bad := range []string{"protected", "../escape", "A", "-x", ".", "a/b", ""} {
		send(bad, "true", 400)
	}
	for name, code := range map[string]int{"invalid": 422, "alias": 409, "taken": 409} {
		send(name, "true", code)
		if _, err := os.Stat(filepath.Join(a.root, name)); !os.IsNotExist(err) {
			t.Fatal("failed creation left a directory")
		}
	}
	if !strings.Contains(send("demo", "true", 200), "Succeeded") {
		t.Fatal("start failed")
	}
	send("demo", "false", 409)
	if !strings.Contains(send("saved", "false", 200), "Saved") {
		t.Fatal("missing save result")
	}
	if !strings.Contains(send("broken", "true", 200), "Failed") {
		t.Fatal("missing failure")
	}
	for _, name := range []string{"demo", "saved", "broken"} {
		for file, want := range map[string]string{"compose.yml": yaml, ".env": "KEY=private-value\n"} {
			path := filepath.Join(a.root, name, file)
			b, err := os.ReadFile(path)
			if err != nil || string(b) != want {
				t.Fatal("file content mismatch")
			}
			info, err := os.Stat(path)
			if err != nil || info.Mode().Perm() != 0600 {
				t.Fatal("unexpected permissions")
			}
		}
	}
}
func TestCreateAuth(t *testing.T) {
	a := fixture(t)
	a.sessions["id"] = session{"ok", time.Now().Add(time.Hour), true}
	a.request(t, "/api/create", "name=demo", "id", "", 403)
	a.request(t, "/api/create", "csrf=ok&name=demo", "id", "https://foreign.example", 403)
	a.busy.Lock()
	defer a.busy.Unlock()
	a.request(t, "/api/create", "csrf=ok&name=demo", "id", "", 409)
}
