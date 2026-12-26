package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"unicode/utf8"
)

const maxCompose = 1 << 20

func readCompose(dir *os.Root, base string) ([]byte, os.FileInfo, error) {
	file, err := dir.OpenFile(base, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Sys().(*syscall.Stat_t).Nlink != 1 {
		return nil, nil, errors.New("expected a regular file without links")
	}
	data, err := io.ReadAll(io.LimitReader(file, maxCompose+1))
	if err != nil || len(data) > maxCompose || !utf8.Valid(data) {
		return nil, nil, errors.New("editor requires UTF-8 files up to 1 MiB")
	}
	return data, info, nil
}

func revision(base string, data []byte) string {
	return fmt.Sprintf("%s-%x", base, sha256.Sum256(data))
}

func (a *app) composeFile(w http.ResponseWriter, r *http.Request) {
	if !a.busy.TryLock() {
		http.Error(w, "Another operation is running", 409)
		return
	}
	defer a.busy.Unlock()
	name := r.URL.Query().Get("name")
	if r.Method == http.MethodPost {
		name = r.PostFormValue("name")
	}
	path, err := a.locate(name)
	if err != nil {
		http.Error(w, "Invalid stack", 400)
		return
	}
	dir, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	defer dir.Close()
	base := filepath.Base(path)
	envFile := r.FormValue("file") == "env"
	if envFile {
		base = ".env"
	}
	old, info, err := readCompose(dir, base)
	missing := envFile && os.IsNotExist(err)
	if missing {
		err = nil
	}
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	if name == a.self || a.inspect(r.Context(), name, path, false).Self {
		http.Error(w, "Stackkeeper is protected", 409)
		return
	}
	version := revision(base, old)
	if missing {
		version = "missing"
	}
	if r.Method == http.MethodGet {
		respond(w, map[string]string{"text": string(old), "version": version, "path": filepath.Join(filepath.Dir(path), base)})
		return
	}
	if version != r.PostFormValue("version") {
		http.Error(w, "File changed on disk. Copy your edits and reopen the editor.", 409)
		return
	}
	data := []byte(r.PostFormValue("text"))
	if bytes.Contains(old, []byte("\r\n")) {
		data = bytes.ReplaceAll(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")), []byte("\n"), []byte("\r\n"))
	}
	if bytes.IndexByte(data, 0) >= 0 || !envFile && len(bytes.TrimSpace(data)) == 0 || len(data) > maxCompose || !utf8.Valid(data) {
		http.Error(w, "Provide nonempty UTF-8 YAML up to 1 MiB", 400)
		return
	}

	// Validate beside the original so relative paths and .env still work.
	temp := ".stackkeeper-" + token() + ".yaml"
	f, err := dir.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer dir.Remove(temp)
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	tmpPath := filepath.Join(filepath.Dir(path), temp)
	var candidate stack
	if envFile {
		candidate = a.inspect(r.Context(), name, path, false, tmpPath)
	} else {
		candidate = a.inspect(r.Context(), name, tmpPath, false)
	}
	if candidate.Project == "" {
		if envFile {
			http.Error(w, "Invalid environment", 422)
			return
		}
		http.Error(w, fmt.Sprintf("Compose config (exit %d)\n%s", candidate.Status.Code, candidate.Status.Error), 422)
		return
	}
	if candidate.Self {
		http.Error(w, "Stackkeeper project name is reserved", 409)
		return
	}
	current, latest, err := readCompose(dir, base)
	resolved, locateErr := a.locate(name)
	if missing && os.IsNotExist(err) && locateErr == nil && resolved == path {
		if err = dir.Link(temp, base); err != nil {
			http.Error(w, "Cannot create .env", 409)
			return
		}
		w.WriteHeader(204)
		return
	}
	if missing || err != nil || locateErr != nil || resolved != path || !os.SameFile(info, latest) || !bytes.Equal(old, current) {
		http.Error(w, "File changed during validation. Reopen the editor.", 409)
		return
	}
	stat := latest.Sys().(*syscall.Stat_t)
	if err = dir.Chown(temp, int(stat.Uid), int(stat.Gid)); err == nil {
		err = dir.Chmod(temp, latest.Mode().Perm())
	}
	if err == nil {
		err = dir.Rename(temp, base)
	}
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
