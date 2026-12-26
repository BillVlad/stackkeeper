package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type result struct {
	Code          int
	Output, Error string
}
type publisher struct {
	PublishedPort int
	Protocol      string
}
type container struct {
	Publishers                              []publisher
	ID, Name, Service, Image, State, Health string
}
type usage struct {
	Type, Size, Reclaimable string
	TotalCount, Active      any
}
type stack struct {
	override            string
	services            map[string]serviceConfig
	Skip                bool
	Name, Path, Project string
	Self                bool
	Status              result
	Containers          []container
}

func (s stack) compose(args ...string) []string {
	base := []string{"compose", "-f", s.Path}
	if s.override != "" {
		base = append(base, "-f", s.override)
	}
	return append(base, args...)
}
func companions(path string) (string, error) {
	dir := filepath.Dir(path)
	override := ""
	for _, file := range []string{".env", "compose.override.yml", "compose.override.yaml"} {
		p := filepath.Join(dir, file)
		info, err := os.Lstat(p)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || !info.Mode().IsRegular() {
			return "", errors.New("Unsafe companion file")
		}
		if file != ".env" && override == "" {
			override = p
		}
	}
	return override, nil
}
func canonical(dir string) (string, error) {
	if !filepath.IsAbs(dir) {
		return "", errors.New("STACKS_DIR must be absolute")
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(real)
	if err != nil || !info.IsDir() || real != filepath.Clean(dir) {
		return "", errors.New("STACKS_DIR must be a directory without symlinks")
	}
	return real, nil
}
func (a *app) locate(name string) (string, error) {
	if !filepath.IsLocal(name) || filepath.Base(name) != name || name == "." || name == archiveDir || strings.ContainsAny(name, "/\\") {
		return "", errors.New("invalid stack name")
	}
	dir := filepath.Join(a.root, name)
	if _, err := canonical(dir); err != nil {
		return "", err
	}
	for _, base := range []string{"compose.yml", "compose.yaml", "docker-compose.yml", "docker-compose.yaml"} {
		path := filepath.Join(dir, base)
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() {
			return "", errors.New("unsafe compose file")
		}
		_, err = companions(path)
		return path, err
	}
	return "", os.ErrNotExist
}
func rows[T any](raw string) ([]T, error) {
	data := bytes.TrimSpace([]byte(raw))
	out := []T{}
	if len(data) == 0 {
		return out, nil
	}
	if data[0] == '[' {
		err := json.Unmarshal(data, &out)
		return out, err
	}
	d := json.NewDecoder(bytes.NewReader(data))
	for {
		var row *T
		err := d.Decode(&row)
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		if row == nil {
			return nil, errors.New("unexpected null")
		}
		out = append(out, *row)
	}
}
func (a *app) command(parent context.Context, stdout, stderr io.Writer, args ...string) int {
	ctx, cancel := context.WithTimeout(parent, a.timeout)
	defer cancel()
	return dockerCommand(ctx, stdout, stderr, args...)
}

func dockerCommand(ctx context.Context, stdout, stderr io.Writer, args ...string) int {
	cmd := exec.CommandContext(ctx, "docker", args...)
	// Stop CLI plugins with the parent on timeout.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	// Compose rejects forced ANSI with plain progress. The browser colors the stream.
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "COMPOSE_ANSI=never", "COMPOSE_PROGRESS=plain"}
	if host := os.Getenv("DOCKER_HOST"); host != "" {
		cmd.Env = append(cmd.Env, "DOCKER_HOST="+host)
	}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	cmd.WaitDelay = 2 * time.Second
	err := cmd.Run()
	if err == nil {
		return 0
	}
	if ctx.Err() != nil {
		fmt.Fprintln(stderr, ctx.Err())
		if ctx.Err() == context.Canceled {
			return 130
		}
		return 124
	}
	var ex *exec.ExitError
	if errors.As(err, &ex) {
		return ex.ExitCode()
	}
	fmt.Fprintln(stderr, err)
	return -1
}
func (a *app) capture(ctx context.Context, args ...string) result {
	var out, diag bytes.Buffer
	code := a.command(ctx, &out, &diag, args...)
	return result{code, out.String(), diag.String()}
}
func (a *app) inspect(ctx context.Context, name, path string, status bool, envFile ...string) stack {
	s := stack{Name: name, Path: path, Self: name == a.self}
	var err error
	s.override, err = companions(path)
	if err != nil {
		s.Status.Error = err.Error()
		return s
	}
	args := s.compose()
	if len(envFile) > 0 {
		args = append(args, "--env-file", envFile[0])
	}
	cfg := a.capture(ctx, append(args, "config", "--format", "json")...)
	var p struct {
		Name     string
		Services map[string]serviceConfig
	}
	if cfg.Code != 0 || json.Unmarshal([]byte(cfg.Output), &p) != nil || p.Name == "" {
		cfg.Output = ""
		cfg.Error += "Cannot determine Compose project"
		s.Status = cfg
		return s
	}
	s.Project = p.Name
	s.services = p.Services
	for _, c := range p.Services {
		if c.Labels["stackkeeper.skip"] == "true" {
			s.Skip = true
		}
	}
	s.Self = s.Self || p.Name == a.self
	if status {
		s.Status = a.capture(ctx, s.compose("ps", "--all", "--format", "json")...)
		if s.Status.Code == 0 {
			var err error
			s.Containers, err = rows[container](s.Status.Output)
			if err != nil {
				s.Status.Error += err.Error()
			} else {
				s.Status.Output = ""
			}
		}
	}
	return s
}
func (a *app) discover(ctx context.Context, status bool) ([]stack, error) {
	if _, err := canonical(a.root); err != nil {
		return nil, err
	}
	dirs, err := os.ReadDir(a.root)
	if err != nil {
		return nil, err
	}
	list := []stack{}
	for _, d := range dirs {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if !d.IsDir() {
			continue
		}
		if path, err := a.locate(d.Name()); err == nil {
			list = append(list, a.inspect(ctx, d.Name(), path, status))
		}
	}
	return list, nil
}
func (a *app) disk(ctx context.Context, w http.ResponseWriter) {
	df := a.capture(ctx, "system", "df", "--format", "json")
	items, err := rows[usage](df.Output)
	if err != nil {
		df.Error += err.Error()
	} else if df.Code == 0 {
		df.Output = ""
	}
	respond(w, map[string]any{"df": df, "items": items, "buildx": a.capture(ctx, "buildx", "du")})
}

var clean = map[string][]string{
	"dangling":   {"image", "prune", "-f"},
	"images":     {"image", "prune", "-a", "-f"},
	"cache":      {"builder", "prune", "-f"},
	"allcache":   {"builder", "prune", "-a", "-f"},
	"containers": {"container", "prune", "-f"},
	"networks":   {"network", "prune", "-f"},
	"system":     {"system", "prune", "-f"},
}

type stream struct{ w http.ResponseWriter }

func (s stream) send(event string, v any) {
	controller := http.NewResponseController(s.w)
	_ = controller.SetWriteDeadline(time.Now().Add(15 * time.Second))
	defer controller.SetWriteDeadline(time.Time{})
	b, _ := json.Marshal(v)
	fmt.Fprintf(s.w, "event: %s\ndata: %s\n\n", event, b)
	s.w.(http.Flusher).Flush()
}
func (s stream) Write(p []byte) (int, error) { s.send("log", string(p)); return len(p), nil }
func (a *app) step(ctx context.Context, s stream, args ...string) bool {
	s.send("log", "\n$ docker "+strings.Join(args, " ")+"\n")
	code := a.command(ctx, s, s, args...)
	s.send("log", fmt.Sprintf("\n[exit %d]\n", code))
	return code == 0
}

var lifecycle = map[string][]string{
	"start":   {"up", "-d", "--no-recreate"},
	"stop":    {"stop"},
	"restart": {"restart"},
}

func (s stack) bulkEligible() bool { return !s.Self && !s.Skip }
func (s stack) unchanged() bool    { p, e := companions(s.Path); return e == nil && p == s.override }
func (s stack) commands(action string, get func(string) string) [][]string {
	cmd := func(args ...string) []string { return append(s.compose("-p", s.Project), args...) }
	if service := get("service"); service != "" {
		switch action {
		case "restart", "stop":
			return [][]string{cmd(action, service)}
		case "update":
			return [][]string{cmd("pull", service), cmd("up", "-d", service)}
		}
	}
	if args, ok := lifecycle[action]; ok {
		return [][]string{cmd(args...)}
	}
	if action == "preview" {
		return [][]string{cmd("config")}
	}
	up := cmd("up", "-d")
	for _, flag := range []string{"build", "remove-orphans", "force-recreate", "wait"} {
		if get(flag) == "true" {
			up = append(up, "--"+flag)
		}
	}
	if action == "dry" {
		up = append(up, "--dry-run")
	}
	if action == "apply" || action == "dry" {
		return [][]string{up}
	}
	return [][]string{cmd("pull", "--ignore-buildable"), up}
}
func (a *app) run(w http.ResponseWriter, r *http.Request) {
	if !a.busy.TryLock() {
		http.Error(w, "Another operation is running", 409)
		return
	}
	defer a.busy.Unlock()
	ctx, finish := a.beginOperation()
	defer finish()
	action := r.PostFormValue("action")
	service := r.PostFormValue("service")
	if service != "" && (strings.HasPrefix(service, "-") || action != "update" && action != "stop" && action != "restart") {
		http.Error(w, "Invalid service", 400)
		return
	}
	_, manage := lifecycle[action]
	args, prune := clean[action]
	var list []stack
	switch {
	case prune:
	case action == "all" || action == "outdated":
		var err error
		list, err = a.discover(ctx, action == "outdated")
		if err != nil {
			if ctx.Err() != nil {
				http.Error(w, "Cancelled", 409)
				return
			}
			http.Error(w, err.Error(), 500)
			return
		}
	case action == "apply" || action == "dry" || action == "preview" || action == "update" || manage:
		name := r.PostFormValue("name")
		path, err := a.locate(name)
		if err != nil {
			http.Error(w, "Invalid stack", 400)
			return
		}
		item := a.inspect(ctx, name, path, false)
		if item.Self {
			http.Error(w, "Stackkeeper is protected", 409)
			return
		}
		if _, ok := item.services[service]; service != "" && !ok {
			http.Error(w, "Invalid service", 400)
			return
		}
		list = []stack{item}
	default:
		http.Error(w, "Unknown operation", 400)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	s := stream{w}
	s.send("log", "Starting…\n")
	summary := map[string]string{}
	record := func(name string, ok bool) {
		if ok {
			summary[name] = "Succeeded"
		} else if ctx.Err() != nil {
			summary[name] = "Cancelled"
		} else {
			summary[name] = "Failed"
		}
	}
	if prune {
		record(action, a.step(ctx, s, args...))
	}
	for _, item := range list {
		if ctx.Err() != nil {
			break
		}
		name := item.Name
		if item.Self {
			summary[name] = "Skipped (self)"
			continue
		}
		if (action == "all" || action == "outdated") && (!item.bulkEligible() || action == "outdated" && a.checkStack(ctx, item).State != "Update available") {
			summary[name] = "Skipped"
			continue
		}
		if item.Project == "" {
			s.send("log", fmt.Sprintf("%s config [exit %d] %s\n", name, item.Status.Code, item.Status.Error))
			record(name, false)
			continue
		}
		path, err := a.locate(name)
		if err != nil || path != item.Path || !item.unchanged() {
			s.send("log", "Stack path changed: "+name+"\n")
			record(name, false)
			continue
		}
		ok := true
		for _, cmd := range item.commands(action, r.PostFormValue) {
			if ctx.Err() != nil || !a.step(ctx, s, cmd...) {
				ok = false
				break
			}
		}
		record(name, ok)
	}
	finishOperation(ctx, s, summary)
}

var listProjects = []string{"compose", "ls", "-a", "--format", "json"}

type project struct{ Name, Status, ConfigFiles string }

func (a *app) external(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	stacks, err := a.discover(ctx, false)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	managed := map[string]bool{a.self: true}
	for _, s := range stacks {
		managed[s.Project] = true
	}
	res := a.capture(ctx, listProjects...)
	projects, err := rows[project](res.Output)
	if res.Code != 0 || err != nil {
		http.Error(w, "Cannot list projects "+res.Error, 502)
		return
	}
	out := []project{}
	for _, p := range projects {
		if managed[p.Name] {
			continue
		}
		inside := false
		for _, f := range strings.Split(p.ConfigFiles, ",") {
			rel, err := filepath.Rel(a.root, strings.TrimSpace(f))
			if err == nil && filepath.IsLocal(rel) {
				inside = true
			}
		}
		if !inside {
			out = append(out, p)
		}
	}
	respond(w, out)
}
