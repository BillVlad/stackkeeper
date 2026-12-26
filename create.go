package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

var stackName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

func (a *app) create(w http.ResponseWriter, r *http.Request) {
	if !a.busy.TryLock() {
		http.Error(w, "Another operation is running", 409)
		return
	}
	defer a.busy.Unlock()
	ctx, finish := a.beginOperation()
	defer finish()
	name, yaml, env := r.PostFormValue("name"), r.PostFormValue("text"), r.PostFormValue("env")
	if !stackName.MatchString(name) || name == a.self {
		http.Error(w, "Invalid or reserved stack name", 400)
		return
	}
	if len(yaml) > maxCompose || len(env) > maxCompose || strings.TrimSpace(yaml) == "" ||
		!utf8.ValidString(yaml) || !utf8.ValidString(env) || strings.ContainsRune(yaml, 0) || strings.ContainsRune(env, 0) {
		http.Error(w, "Provide valid UTF-8 files up to 1 MiB each", 400)
		return
	}
	if _, err := canonical(a.root); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	root, err := os.OpenRoot(a.root)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer root.Close()
	if err = root.Mkdir(name, 0700); err != nil {
		if os.IsExist(err) {
			http.Error(w, "Stack directory already exists", 409)
		} else {
			http.Error(w, err.Error(), 500)
		}
		return
	}
	// Roll back only entries created here, never an existing directory tree.
	committed := false
	defer func() {
		if !committed {
			root.Remove(name)
		}
	}()
	dir, err := root.OpenRoot(name)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer dir.Close()
	var files []string
	defer func() {
		if !committed {
			for _, file := range files {
				dir.Remove(file)
			}
		}
	}()
	write := func(file, content string) error {
		f, err := dir.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		files = append(files, file)
		_, err = f.WriteString(content)
		if err == nil {
			err = f.Sync()
		}
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		return err
	}
	if env != "" {
		err = write(".env", env)
	}
	if err == nil {
		err = write("compose.yml", yaml)
	}
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	path, err := a.locate(name)
	if err != nil || path != filepath.Join(a.root, name, "compose.yml") {
		http.Error(w, "Invalid stack", 400)
		return
	}
	item := a.inspect(ctx, name, path, false)
	if item.Project == "" {
		// Compose diagnostics may quote private .env values.
		http.Error(w, fmt.Sprintf("Invalid Compose configuration (exit %d)", item.Status.Code), 422)
		return
	}
	if item.Self || item.Project != name {
		http.Error(w, "Compose project name must match the new stack name", 409)
		return
	}
	stacks, err := a.discover(ctx, false)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	for _, other := range stacks {
		if other.Name != name && other.Project == name {
			http.Error(w, "Compose project already exists", 409)
			return
		}
	}
	existing := a.capture(ctx, "ps", "-aq", "--filter", "label=com.docker.compose.project="+name)
	if existing.Code != 0 {
		http.Error(w, fmt.Sprintf("Docker (exit %d)\n%s%s", existing.Code, existing.Error, existing.Output), 502)
		return
	}
	if strings.TrimSpace(existing.Output) != "" {
		http.Error(w, "Compose project already exists", 409)
		return
	}
	if err = inheritOwner(root, dir, files); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if ctx.Err() != nil {
		http.Error(w, "Cancelled", 409)
		return
	}
	committed = true
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	s := stream{w}
	s.send("created", name)
	status := "Saved"
	if r.PostFormValue("start") == "true" {
		status = "Succeeded"
		if !a.step(ctx, s, "compose", "-f", path, "-p", name, "up", "-d") {
			status = "Failed"
			if ctx.Err() != nil {
				status = "Saved; startup cancelled"
			}
		}
	}
	finishOperation(ctx, s, map[string]string{name: status})
}
