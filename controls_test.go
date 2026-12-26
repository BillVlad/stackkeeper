package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestControlsAndLogs(t *testing.T) {
	a := fixture(t)
	a.sessions["id"] = session{"ok", time.Now().Add(time.Hour), true}
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	fake := `#!/bin/sh
if [ "$1" = compose ] && [ "$COMPOSE_PROGRESS" = plain ] && [ "$COMPOSE_ANSI" = always ]; then
  echo "incompatible Compose progress and ANSI settings" >&2
  exit 1
fi
if [ "$1" = logs ]; then
  echo "output for $6"
  echo "stderr line" >&2
  exit 0
fi
case "$4" in
config) echo '{"name":"demo"}';;
ps) echo '{"ID":"abc123","Name":"test-1","State":"running"}';;
-p) echo "action $6 $7 $8";;
*) exit 12;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"demo", a.self} {
		dir := filepath.Join(a.root, name)
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "compose.yml"), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for action, expected := range map[string]string{"start": "up -d --no-recreate", "stop": "stop", "restart": "restart"} {
		body := "action=" + action + "&name="
		a.request(t, "/api/run", body+"demo", "id", "", 403)
		a.request(t, "/api/run", "csrf=ok&"+body+a.self, "id", "", 409)
		w := a.request(t, "/api/run", "csrf=ok&"+body+"demo", "id", "", 200)
		if !strings.Contains(w.Body.String(), "action "+expected) || strings.Contains(w.Body.String(), "pull") {
			t.Fatal(w.Body.String())
		}
	}
	const path = "/api/logs?name=demo&id="
	a.request(t, path+"abc123", "", "", "", 401)
	a.request(t, path+"other", "", "id", "", 404)
	w := a.request(t, path+"abc123", "", "id", "", 200)
	for _, want := range []string{"event: connected", "output for abc123", "stderr line", "event: done"} {
		if !strings.Contains(w.Body.String(), want) {
			t.Fatal(w.Body.String())
		}
	}
}
