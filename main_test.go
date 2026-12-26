package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func TestPaths(t *testing.T) {
	a := &app{root: t.TempDir()}
	if _, err := canonical("relative"); err == nil {
		t.Fatal("relative root")
	}
	for _, invalid := range []string{"", "..", ".", "/etc", "x/y", "../other", "a/../b"} {
		if _, err := a.locate(invalid); err == nil {
			t.Fatal(invalid)
		}
	}
	dir := filepath.Join(a.root, "web")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.Mkdir(dir, 0700))
	for _, name := range []string{"docker-compose.yaml", "docker-compose.yml", "compose.yaml", "compose.yml"} {
		path := filepath.Join(dir, name)
		must(os.WriteFile(path, nil, 0600))
		if p, e := a.locate("web"); p != path || e != nil {
			t.Fatal(p, e)
		}
	}
	must(os.Symlink(dir, filepath.Join(a.root, "link")))
	if _, err := a.locate("link"); err == nil {
		t.Fatal("linked directory")
	}
	path := filepath.Join(dir, "compose.yml")
	must(os.Remove(path))
	must(os.Symlink(filepath.Join(t.TempDir(), "outside"), path))
	if _, err := a.locate("web"); err == nil {
		t.Fatal("linked file")
	}
}
func TestRows(t *testing.T) {
	ps, err := rows[container]("{\"Service\":\"api\",\"Health\":\"healthy\"}\n{\"Service\":\"db\"}\n")
	if err != nil || len(ps) != 2 || ps[0].Health != "healthy" || ps[1].Service != "db" {
		t.Fatal(ps, err)
	}
	df, err := rows[usage]("{\"Type\":\"Images\",\"Active\":\"2\"}\n{\"Type\":\"Build Cache\",\"TotalCount\":3}")
	if err != nil || len(df) != 2 || df[1].Type != "Build Cache" {
		t.Fatal(df, err)
	}
	for _, s := range []string{"", " \n", "[]", "[{}]"} {
		if _, e := rows[container](s); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := rows[usage]("{}\nbad"); e == nil {
		t.Fatal("bad JSON")
	}
}
func fixture(t *testing.T) *app {
	hash, err := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	return &app{root: t.TempDir(), self: "protected", timeout: time.Second, user: "test", hash: hash, sessions: map[string]session{}, retry: map[string]time.Time{}}
}
func (a *app) request(t *testing.T, path, body, cookie, origin string, code int) *httptest.ResponseRecorder {
	t.Helper()
	method := "GET"
	if body != "" {
		method = "POST"
	}
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	r.AddCookie(&http.Cookie{Name: "sid", Value: cookie})
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	if w.Code != code {
		t.Fatalf("%s got %d expected %d: %s", path, w.Code, code, w.Body.String())
	}
	return w
}
func TestAuthCSRF(t *testing.T) {
	a := fixture(t)
	a.request(t, "/api/stacks", "", "", "", 401)
	w := a.request(t, "/login", "", "", "", 200)
	id := w.Result().Cookies()[0].Value
	credentials := "user=test&password=secret"
	a.request(t, "/login", credentials, id, "", 403)
	credentials += "&csrf=" + a.sessions[id].csrf
	a.request(t, "/login", credentials, id, "https://other.invalid", 403)
	w = a.request(t, "/login", credentials, id, "http://example.com", 204)
	c := w.Result().Cookies()[0]
	if c.Value == id || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode {
		t.Fatal("session cookie")
	}
	id = c.Value
	a.request(t, "/api/stacks", "", id, "", 200)
	a.request(t, "/logout", "csrf=bad", id, "", 403)
	body := "csrf=" + a.sessions[id].csrf
	a.request(t, "/logout", body, id, "null", 403)
	r := httptest.NewRequest("POST", "/", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Referer", "http://foreign.example/")
	if a.validPost(r, a.sessions[id]) {
		t.Fatal("foreign referer")
	}
	a.request(t, "/logout", body, id, "", 204)
	a.request(t, "/api/stacks", "", id, "", 401)
	a.sessions[id] = session{"old", time.Now().Add(-time.Hour), true}
	a.request(t, "/api/stacks", "", id, "", 401)
}
func TestSelfAndBusy(t *testing.T) {
	a := fixture(t)
	a.sessions["id"] = session{"ok", time.Now().Add(time.Hour), true}
	dir := filepath.Join(a.root, "alias")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "compose.yml"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	fake := "#!/bin/sh\ncase \"$4\" in\nconfig) echo '{\"name\":\"protected\"}';;\n*) exit 42;;\nesac\n"
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	body := url.Values{"action": {"update"}, "name": {"alias"}, "csrf": {"ok"}}.Encode()
	a.request(t, "/api/run", body, "id", "", 409)
	w := a.request(t, "/api/run", "csrf=ok&action=all", "id", "", 200)
	if !strings.Contains(w.Body.String(), "Skipped (self)") {
		t.Fatal(w.Body.String())
	}
	a.busy.Lock()
	a.request(t, "/api/run", "csrf=ok&action=cache", "id", "", 409)
	a.busy.Unlock()
	a.request(t, "/api/run", "csrf=ok&action=volumes", "id", "", 400)
	for action := range clean {
		w = a.request(t, "/api/run", "csrf=ok&action="+action, "id", "", 200)
		if !strings.Contains(w.Body.String(), "exit 42") || !strings.Contains(w.Body.String(), "Failed") {
			t.Fatal(action, w.Body.String())
		}
	}
}
