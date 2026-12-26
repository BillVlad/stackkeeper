package main

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRemoveStack(t *testing.T) {
	for _, scenario := range []string{"success", "wrong", "csrf", "self", "changed", "duplicate", "down-error", "symlink"} {
		t.Run(scenario, func(t *testing.T) {
			a := fixture(t)
			a.sessions["id"] = session{"ok", time.Now().Add(time.Hour), true}
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			bin := t.TempDir()
			t.Setenv("PATH", bin)
			fake := `#!/bin/sh
if [ "$4" = config ]; then
  echo '{"name":"example"}'
elif [ "$6" = down ]; then
  echo "$@" > "$PATH/called"
  if [ -f "$PATH/fail" ]; then exit 7; fi
else
  exit 1
fi
`
			must(os.WriteFile(filepath.Join(bin, "docker"), []byte(fake), 0700))
			dir := filepath.Join(a.root, "demo")
			path := filepath.Join(dir, "compose.yaml")
			must(os.Mkdir(dir, 0700))
			must(os.WriteFile(path, []byte("services: {}"), 0600))
			must(os.WriteFile(filepath.Join(dir, ".env"), []byte("KEY=test"), 0600))
			form := url.Values{"name": {"demo"}, "path": {path}, "project": {"example"}, "csrf": {"ok"}, "password": {"secret"}}
			want := 200
			switch scenario {
			case "wrong":
				form.Set("password", "wrong")
				want = 400
			case "csrf":
				form.Del("csrf")
				want = 403
			case "self":
				a.self = "example"
				want = 409
			case "changed":
				form.Set("project", "outdated")
				want = 409
			case "duplicate":
				must(os.Mkdir(filepath.Join(a.root, "other"), 0700))
				must(os.WriteFile(filepath.Join(a.root, "other", "compose.yml"), nil, 0600))
				want = 409
			case "down-error":
				must(os.WriteFile(filepath.Join(bin, "fail"), nil, 0600))
			case "symlink":
				must(os.Symlink(t.TempDir(), filepath.Join(a.root, archiveDir)))
				want = 500
			}
			w := a.request(t, "/api/remove", form.Encode(), "id", "", want)
			if strings.Contains(w.Body.String(), "secret") {
				t.Fatal("password exposed")
			}
			cmd, err := os.ReadFile(filepath.Join(bin, "called"))
			if want != 200 {
				if !os.IsNotExist(err) {
					t.Fatal("unexpected down")
				}
			} else if string(cmd) != "compose -f "+path+" -p example down\n" {
				t.Fatalf("unexpected command %s", cmd)
			}
			if scenario == "wrong" {
				a.request(t, "/api/remove", form.Encode(), "id", "", 429)
			}
			if scenario != "success" {
				_, err := os.Stat(path)
				must(err)
				if scenario == "down-error" && !strings.Contains(w.Body.String(), "Failed") {
					t.Fatal(w.Body.String())
				}
				return
			}
			paths, err := filepath.Glob(filepath.Join(a.root, archiveDir, "*", "demo", ".env"))
			must(err)
			if len(paths) != 1 || !strings.Contains(w.Body.String(), "Archived") {
				t.Fatal(paths, w.Body.String())
			}
			data, err := os.ReadFile(paths[0])
			must(err)
			if string(data) != "KEY=test" {
				t.Fatal("missing archive data")
			}
			items, err := a.discover(context.Background(), false)
			must(err)
			if len(items) != 0 {
				t.Fatal(items)
			}
		})
	}
}
