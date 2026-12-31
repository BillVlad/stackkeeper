package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const proxySocket = "/run/stackkeeper-proxy/control.sock"

type proxies map[string]string

func (p proxies) valid() bool {
	if p == nil {
		return false
	}
	for k, v := range p {
		if len(v) > 2048 || strings.ContainsAny(v, "\r\n\x00") {
			return false
		}
		if k == "no-proxy" {
			continue
		}
		if k != "http-proxy" && k != "https-proxy" {
			return false
		}
		u, e := url.Parse(v)
		if e != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
			return false
		}
	}
	return len(p) == 0 || p["http-proxy"] != "" || p["https-proxy"] != ""
}
func (a *app) proxy(w http.ResponseWriter, r *http.Request) {
	var body bytes.Buffer
	if r.Method == "POST" {
		if !a.busy.TryLock() {
			http.Error(w, "Another operation is running", 409)
			return
		}
		defer a.busy.Unlock()
		if !a.verifyPassword(w, r, false) {
			return
		}
		p := proxies{}
		for _, k := range []string{"http-proxy", "https-proxy", "no-proxy"} {
			if v := strings.TrimSpace(r.PostFormValue(k)); v != "" {
				p[k] = v
			}
		}
		if !p.valid() || r.PostFormValue("confirm") != "restart" || (len(p) == 0 && r.PostFormValue("disable") != "true") {
			http.Error(w, "Invalid proxy settings", 400)
			return
		}
		json.NewEncoder(&body).Encode(p)
	}
	client := http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", proxySocket)
	}}}
	req, _ := http.NewRequestWithContext(r.Context(), r.Method, "http://localhost/proxy", &body)
	resp, err := client.Do(req)
	if err != nil {
		http.Error(w, "Proxy helper unavailable", 503)
		return
	}
	defer resp.Body.Close()
	w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
	w.WriteHeader(resp.StatusCode)
	io.Copy(w, io.LimitReader(resp.Body, 8192))
}

type proxyHelper struct {
	path     string
	validate func(string) error
	restart  func() error
	mu       sync.Mutex
	state    string
}

func hostCommand(timeout time.Duration, cmd string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return exec.CommandContext(ctx, cmd, args...).Run()
}
func serveProxy() error {
	if err := os.MkdirAll(filepath.Dir(proxySocket), 0700); err != nil {
		return err
	}
	if info, err := os.Lstat(proxySocket); err == nil && info.Mode()&os.ModeSocket != 0 {
		if err = os.Remove(proxySocket); err != nil {
			return err
		}
	}
	listener, err := net.Listen("unix", proxySocket)
	if err != nil {
		return err
	}
	defer listener.Close()
	if err = os.Chmod(proxySocket, 0600); err != nil {
		return err
	}
	helper := &proxyHelper{
		path: "/etc/docker/daemon.json",
		validate: func(file string) error {
			return hostCommand(12*time.Second, "dockerd", "--validate", "--config-file", file)
		},
		restart: func() error { return hostCommand(3*time.Minute, "systemctl", "restart", "docker.service") },
	}
	srv := http.Server{Handler: helper, ReadTimeout: 10 * time.Second, WriteTimeout: 25 * time.Second}
	return srv.Serve(listener)
}

func readDaemon(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("invalid daemon file")
	}
	return os.ReadFile(path)
}
func writeDaemon(path string, data []byte, validate func(string) error) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".stackkeeper-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	if e := file.Close(); err == nil {
		err = e
	}
	if err == nil && validate != nil {
		err = validate(file.Name())
	}
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
func (h *proxyHelper) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/proxy" || (r.Method != "POST" && r.Method != "GET") {
		http.NotFound(w, r)
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	raw, err := readDaemon(h.path)
	config := map[string]json.RawMessage{}
	if err != nil || (len(bytes.TrimSpace(raw)) > 0 && json.Unmarshal(raw, &config) != nil) || config == nil {
		http.Error(w, "Cannot read daemon.json", 409)
		return
	}
	if r.Method == "GET" {
		var current proxies
		if data, ok := config["proxies"]; ok {
			json.Unmarshal(data, &current)
		}
		respond(w, map[string]any{"enabled": current["http-proxy"] != "" || current["https-proxy"] != "", "status": h.state})
		return
	}
	if h.state == "restarting" {
		http.Error(w, "Another operation is running", 409)
		return
	}
	var p proxies
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8192))
	if err != nil || json.Unmarshal(data, &p) != nil || !p.valid() {
		http.Error(w, "Invalid proxy settings", 400)
		return
	}
	if len(p) == 0 {
		delete(config, "proxies")
	} else {
		config["proxies"], _ = json.Marshal(p)
	}
	next, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		http.Error(w, "Cannot read daemon.json", 409)
		return
	}
	if raw != nil {
		if err = writeDaemon(h.path+".stackkeeper.bak", raw, nil); err != nil {
			http.Error(w, "Backup failed", 500)
			return
		}
	}
	if err = writeDaemon(h.path, next, h.validate); err != nil {
		http.Error(w, "Docker configuration rejected", 422)
		return
	}
	h.state = "restarting"
	w.WriteHeader(202)
	time.AfterFunc(2*time.Second, func() { h.apply(raw, next) })
}
func (h *proxyHelper) apply(old, next []byte) {
	result := "applied"
	if h.restart() != nil {
		result = "restart_failed"
		current, err := readDaemon(h.path)
		if err == nil && bytes.Equal(current, next) {
			if old == nil {
				err = os.Remove(h.path)
			} else {
				err = writeDaemon(h.path, old, nil)
			}
			if err == nil && h.restart() == nil {
				result = "rolled_back"
			}
		}
	}
	h.mu.Lock()
	h.state = result
	h.mu.Unlock()
}
