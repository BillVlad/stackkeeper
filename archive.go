package main

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var bucketPattern = regexp.MustCompile("^[0-9]{8}T[0-9]{6}Z-[0-9a-f]{12}$")

type archivedStack struct {
	ID, Name, Date string
	Conflict       bool
}

func archiveEntry(root *os.Root, id string) (archivedStack, bool) {
	var entry archivedStack
	if !bucketPattern.MatchString(id) {
		return entry, false
	}
	date, err := time.Parse("20060102T150405Z", id[:16])
	if err != nil {
		return entry, false
	}
	path := filepath.Join(archiveDir, id)
	info, err := root.Lstat(path)
	if err != nil || !info.IsDir() {
		return entry, false
	}
	dir, err := root.Open(path)
	if err != nil {
		return entry, false
	}
	defer dir.Close()
	files, err := dir.ReadDir(-1)
	if err != nil || len(files) != 1 || !files[0].IsDir() {
		return entry, false
	}
	name := files[0].Name()
	if name == archiveDir || strings.ContainsAny(name, "/\\") || !filepath.IsLocal(name) {
		return entry, false
	}
	_, err = root.Lstat(name)
	return archivedStack{id, name, date.Format(time.RFC3339), !os.IsNotExist(err)}, true
}

// Refuse permanent deletion if the archive contains a mounted filesystem.
func hasMount(path string) bool {
	data, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return true
	}
	unescape := strings.NewReplacer("\\040", " ", "\\011", "\t", "\\012", "\n", "\\134", "\\")
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		mount := unescape.Replace(fields[4])
		if mount == path || strings.HasPrefix(mount, path+"/") {
			return true
		}
	}
	return false
}

func (a *app) archive(w http.ResponseWriter, r *http.Request) {
	if !a.busy.TryLock() {
		http.Error(w, "Another operation is running", 409)
		return
	}
	defer a.busy.Unlock()
	if r.Method == "POST" && !a.verifyPassword(w, r, false) {
		return
	}
	if _, err := canonical(a.root); err != nil {
		http.Error(w, "Invalid stack", 400)
		return
	}
	root, err := os.OpenRoot(a.root)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer root.Close()
	info, err := root.Lstat(archiveDir)
	if r.Method == "GET" && os.IsNotExist(err) {
		respond(w, []archivedStack{})
		return
	}
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		http.Error(w, "Cannot open archive", 409)
		return
	}
	if r.Method == "GET" {
		dirs, err := os.ReadDir(filepath.Join(a.root, archiveDir))
		if err != nil {
			http.Error(w, "Cannot open archive", 500)
			return
		}
		entries := []archivedStack{}
		for i := len(dirs) - 1; i >= 0; i-- {
			if entry, ok := archiveEntry(root, dirs[i].Name()); ok {
				entries = append(entries, entry)
			}
		}
		respond(w, entries)
		return
	}
	entry, ok := archiveEntry(root, r.PostFormValue("id"))
	if !ok || entry.Name != r.PostFormValue("name") {
		http.Error(w, "Archive entry changed", 409)
		return
	}
	bucket := filepath.Join(archiveDir, entry.ID)
	path := filepath.Join(bucket, entry.Name)
	switch r.PostFormValue("action") {
	case "restore":
		if entry.Conflict || entry.Name == a.self {
			http.Error(w, "Stack directory already exists", 409)
			return
		}
		err = root.Rename(path, entry.Name)
	case "purge":
		if hasMount(filepath.Join(a.root, bucket)) {
			http.Error(w, "Archive contains a mount", 409)
			return
		}
		err = root.RemoveAll(path)
	default:
		http.Error(w, "Unknown operation", 400)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	root.Remove(bucket)
	w.WriteHeader(204)
}
