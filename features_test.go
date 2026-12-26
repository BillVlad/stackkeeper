package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestManifest(t *testing.T) {
	now := time.Now()
	for _, raw := range []string{`{"schemaVersion":2}`, `{"schemaVersion":2,"manifests":[{"digest":"sha256:child"}]}`} {
		m := parseManifest(raw, now)
		if !m.fresh(now) || m.fresh(now.Add(30*time.Minute)) || m.compare([]string{fmt.Sprintf("repo@sha256:%x", sha256.Sum256([]byte(raw)))}).State != "Up to date" || m.compare([]string{"repo@sha256:old"}).State != "Update available" {
			t.Fatal(m)
		}
	}
	if parseManifest(`{"schemaVersion":2,"manifests":[{"digest":"sha256:child"}]}`, now).compare([]string{"repo@sha256:child"}).State != "Up to date" {
		t.Fatal("child")
	}
}

func TestCompanions(t *testing.T) {
	d := t.TempDir()
	for _, f := range []string{"compose.override.yaml", "compose.override.yml"} {
		if err := os.WriteFile(filepath.Join(d, f), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	p := filepath.Join(d, "compose.yml")
	o, e := companions(p)
	if e != nil || filepath.Base(o) != "compose.override.yml" {
		t.Fatal(o, e)
	}
	s := stack{Path: p, override: o, Project: "demo"}
	args := s.commands("apply", func(k string) string {
		if k == "remove-orphans" {
			return "true"
		}
		return ""
	})
	if len(args) != 1 || strings.Join(args[0], " ") != "compose -f "+p+" -f "+o+" -p demo up -d --remove-orphans" {
		t.Fatal(args)
	}
	if err := os.Symlink("/outside", filepath.Join(d, ".env")); err != nil {
		t.Fatal(err)
	}
	if _, err := companions(p); err == nil {
		t.Fatal("symlink")
	}
}

func TestServiceCommands(t *testing.T) {
	s := stack{Path: "file", Project: "app", Skip: true}
	if s.bulkEligible() {
		t.Fatal("pinned")
	}
	for action, want := range map[string]string{"stop": "stop api", "restart": "restart api", "update": "pull api,up -d api"} {
		var got []string
		for _, cmd := range s.commands(action, func(string) string { return "api" }) {
			got = append(got, strings.Join(cmd[5:], " "))
		}
		if strings.Join(got, ",") != want {
			t.Fatal(got)
		}
	}
}

func TestStackLogArgs(t *testing.T) {
	s := stack{Path: "file", Project: "app"}
	if strings.Join(s.logArgs("", "1000"), " ") != "compose -f file -p app logs -f --tail 1000" {
		t.Fatal("logs")
	}
}

func TestReadOnly(t *testing.T) {
	a := fixture(t)
	a.readOnly = true
	a.sessions["id"] = session{"ok", time.Now().Add(time.Hour), true}
	for _, path := range []string{"create", "remove", "compose", "archive", "proxy"} {
		a.request(t, "/api/"+path, "csrf=ok", "id", "", 403)
	}
	if strings.Join(listProjects, " ") != "compose ls -a --format json" {
		t.Fatal(listProjects)
	}
}

func TestCheckAndBulk(t *testing.T) {
	a := fixture(t)
	a.sessions["id"] = session{"ok", time.Now().Add(time.Hour), true}
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	for _, name := range []string{"pinned", "demo"} {
		d := filepath.Join(a.root, name)
		if err := os.Mkdir(d, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "compose.yml"), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	fake := `#!/bin/sh
case "$1" in
image) echo '[{"RepoDigests":["web@sha256:old"]}]';;
buildx) echo hit >> "$PATH/count"; echo '{"schemaVersion":2}';;
compose)
 case "$4" in
 config)
 case "$3" in
 */pinned/*) echo '{"name":"pinned","services":{"api":{"image":"web:v1","labels":{"stackkeeper.skip":"true"}}}}';;
 *) echo '{"name":"demo","services":{"api":{"image":"web:v1"}}}';;
 esac;;
 ps) echo '{"Service":"api","Name":"test"}';;
 images) echo '[{"ContainerName":"test","ID":"abc"}]';;
 -p) echo "run $5 $6";;
 esac;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	a.request(t, "/api/check", "name=demo", "id", "", 403)
	for _, form := range []string{"", "&name=demo", "&force=true"} {
		w := a.request(t, "/api/check", "csrf=ok"+form, "id", "", 200)
		if !strings.Contains(w.Body.String(), "Update available") {
			t.Fatal(w.Body.String())
		}
	}
	for _, action := range []string{"all", "outdated"} {
		w := a.request(t, "/api/run", "csrf=ok&action="+action, "id", "", 200)
		if strings.Contains(w.Body.String(), "run pinned") || !strings.Contains(w.Body.String(), "run demo pull") {
			t.Fatal(w.Body.String())
		}
	}
	data, err := os.ReadFile(filepath.Join(bin, "count"))
	if err != nil || string(data) != "hit\nhit\n" {
		t.Fatal(string(data), err)
	}
}
