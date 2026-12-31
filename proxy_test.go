package main

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProxyDaemonFile(t *testing.T) {
	for _, tc := range []struct {
		name, contents string
		valid          bool
	}{
		{"empty", "", true},
		{"whitespace", " \t\r\n", true},
		{"invalid", `{"private":`, false},
		{"null", "null", false},
		{"array", "[]", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "daemon.json")
			if err := os.WriteFile(path, []byte(tc.contents), 0600); err != nil {
				t.Fatal(err)
			}
			const body = `{"https-proxy":"http://private:3128"}`
			validated := false
			h := proxyHelper{path: path, validate: func(candidate string) error {
				data, err := os.ReadFile(candidate)
				var cfg struct{ Proxies proxies }
				if err != nil || json.Unmarshal(data, &cfg) != nil || cfg.Proxies["https-proxy"] != "http://private:3128" {
					t.Fatal("invalid proxy candidate")
				}
				validated = true
				return errors.New("stop before restart")
			}}
			for _, method := range []string{"GET", "POST"} {
				w := httptest.NewRecorder()
				h.ServeHTTP(w, httptest.NewRequest(method, "/proxy", strings.NewReader(body)))
				want := 409
				if tc.valid {
					want = 200
					if method == "POST" {
						want = 422
					}
				}
				if w.Code != want || strings.Contains(w.Body.String(), "private") {
					t.Fatalf("%s: %d %s", method, w.Code, w.Body)
				}
				if data, err := os.ReadFile(path); err != nil || string(data) != tc.contents {
					t.Fatal("original configuration changed")
				}
			}
			if validated != tc.valid {
				t.Fatal("unexpected validation state")
			}
			backup, err := os.ReadFile(path + ".stackkeeper.bak")
			if tc.valid && (err != nil || string(backup) != tc.contents) || !tc.valid && !os.IsNotExist(err) {
				t.Fatal("unexpected backup")
			}
		})
	}
}
