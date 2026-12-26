package main

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEditor(t *testing.T) {
	a := fixture(t)
	a.sessions["id"] = session{"ok", time.Now().Add(time.Hour), true}
	dir := filepath.Join(a.root, "demo")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.Mkdir(dir, 0700))
	path := filepath.Join(dir, "compose.yml")
	old := []byte("services: {}\n")
	must(os.WriteFile(path, old, 0600))
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	fake := `#!/bin/sh
read line < "$3"
case "$line" in
bad) exit 1;;
self) echo '{"name":"protected"}';;
*) echo '{"name":"demo"}';;
esac
`
	must(os.WriteFile(filepath.Join(bin, "docker"), []byte(fake), 0700))
	const api = "/api/compose"
	a.request(t, api+"?name=demo", "", "", "", 401)
	a.request(t, api+"?name=demo", "", "id", "", 200)
	a.request(t, api+"?name=../demo", "", "id", "", 400)
	a.request(t, api, "name=demo", "id", "", 403)
	form := url.Values{"name": {"demo"}, "csrf": {"ok"}, "version": {revision("compose.yml", old)}}
	save := func(text string, status int) {
		form.Set("text", text)
		a.request(t, api, form.Encode(), "id", "", status)
	}
	save("bad", 422)
	save("self", 409)
	save("", 400)
	updated := strings.Repeat("# example\n", 1200) + string(old)
	save(updated, 204)
	save("stale", 409)
	data, err := os.ReadFile(path)
	must(err)
	info, err := os.Stat(path)
	must(err)
	files, err := os.ReadDir(dir)
	must(err)
	if string(data) != updated || info.Mode().Perm() != 0600 || len(files) != 1 {
		t.Fatal("unexpected file content, permissions or temporary files")
	}
	form.Set("file", "env")
	form.Set("version", "missing")
	save("KEY=value", 204)
	save("KEY=other", 409)
	form.Set("version", revision(".env", []byte("KEY=value")))
	save("", 204)
	must(os.Remove(filepath.Join(dir, ".env")))
	must(os.Symlink(path, filepath.Join(dir, ".env")))
	a.request(t, api+"?name=demo&file=env", "", "id", "", 400)
}
