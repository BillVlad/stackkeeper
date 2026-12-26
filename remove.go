package main

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const archiveDir = ".stackkeeper-archive"

// Reserve a private destination before stopping any containers.
func reserveArchive(root *os.Root) (string, error) {
	err := root.Mkdir(archiveDir, 0700)
	created := err == nil
	if !created && !os.IsExist(err) {
		return "", err
	}
	info, err := root.Lstat(archiveDir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return "", errors.New("unsafe archive directory")
	}
	if created {
		if err := archiveOwner(root, archiveDir); err != nil {
			root.Remove(archiveDir)
			return "", err
		}
	}
	bucket := filepath.Join(archiveDir, time.Now().UTC().Format("20060102T150405Z")+"-"+token()[:12])
	if err := root.Mkdir(bucket, 0700); err != nil {
		return "", err
	}
	if err := archiveOwner(root, bucket); err != nil {
		root.Remove(bucket)
		return "", err
	}
	return bucket, nil
}

func archiveOwner(root *os.Root, path string) error {
	dir, err := root.OpenRoot(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	return inheritOwner(root, dir, nil)
}

func (a *app) removeStack(w http.ResponseWriter, r *http.Request) {
	if !a.busy.TryLock() {
		http.Error(w, "Another operation is running", 409)
		return
	}
	defer a.busy.Unlock()
	ctx, finish := a.beginOperation()
	defer finish()
	if !a.verifyPassword(w, r, false) {
		return
	}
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
	if item.Project == "" || item.Project != r.PostFormValue("project") || path != r.PostFormValue("path") {
		http.Error(w, "Stack changed. Refresh and retry.", 409)
		return
	}
	stacks, err := a.discover(ctx, false)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	for _, other := range stacks {
		if other.Name != name && other.Project == item.Project {
			http.Error(w, "Multiple stacks share this project", 409)
			return
		}
	}
	root, err := os.OpenRoot(a.root)
	if err != nil {
		http.Error(w, "Cannot prepare archive", 500)
		return
	}
	defer root.Close()
	before, err := root.Lstat(name)
	if err != nil || !before.IsDir() {
		http.Error(w, "Invalid stack", 400)
		return
	}
	bucket, err := reserveArchive(root)
	if err != nil {
		http.Error(w, "Cannot prepare archive", 500)
		return
	}
	dest := filepath.Join(bucket, name)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	s := stream{w}
	status := "Failed"
	if a.step(ctx, s, "compose", "-f", path, "-p", item.Project, "down") && ctx.Err() == nil {
		status = "Archive failed after down"
		after, statErr := root.Lstat(name)
		if statErr == nil && os.SameFile(before, after) {
			if err := root.Rename(name, dest); err == nil {
				status = "Archived"
				s.send("log", filepath.Join(a.root, dest)+"\n")
			} else {
				s.send("log", err.Error()+"\n")
			}
		}
	}
	if status != "Archived" {
		root.Remove(bucket)
		if ctx.Err() != nil && status == "Failed" {
			status = "Cancelled"
		}
	}
	finishOperation(ctx, s, map[string]string{name: status})
}
