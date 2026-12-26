package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"
)

type serviceConfig struct {
	Image  string
	Build  any
	Labels map[string]string
}
type imageCheck struct{ State, Detail string }
type manifest struct {
	expires time.Time
	digests map[string]bool
	problem string
}

func parseManifest(raw string, now time.Time) manifest {
	m := manifest{expires: now.Add(30 * time.Minute)}
	var index struct {
		SchemaVersion int
		Manifests     []struct{ Digest string }
	}
	if json.Unmarshal([]byte(raw), &index) != nil || index.SchemaVersion == 0 {
		m.problem = "Invalid registry manifest"
		return m
	}
	m.digests = map[string]bool{fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(raw))): true}
	for _, d := range index.Manifests {
		if d.Digest != "" {
			m.digests[d.Digest] = true
		}
	}
	return m
}
func (m manifest) fresh(now time.Time) bool { return now.Before(m.expires) }
func (m manifest) compare(local []string) imageCheck {
	if m.problem != "" {
		return imageCheck{"Unknown", m.problem}
	}
	for _, ref := range local {
		_, digest, _ := strings.Cut(ref, "@")
		if m.digests[digest] {
			return imageCheck{"Up to date", ""}
		}
	}
	return imageCheck{"Update available", ""}
}
func problem(r result) imageCheck {
	return imageCheck{"Unknown", fmt.Sprintf("Docker (%d) %s", r.Code, strings.TrimSpace(r.Error))}
}
func (a *app) checkImage(ctx context.Context, id, ref string) imageCheck {
	if id == "" || strings.HasPrefix(id, "-") {
		return imageCheck{"Unknown", "Missing image ID"}
	}
	local := a.capture(ctx, "image", "inspect", id)
	var images []struct{ RepoDigests []string }
	if local.Code != 0 || json.Unmarshal([]byte(local.Output), &images) != nil || len(images) == 0 {
		return problem(local)
	}
	if len(images[0].RepoDigests) == 0 {
		return imageCheck{"Local", ""}
	}
	m := a.remote[ref]
	if !m.fresh(time.Now()) {
		r := a.capture(ctx, "buildx", "imagetools", "inspect", ref, "--raw")
		m = parseManifest(r.Output, time.Now())
		if r.Code != 0 {
			m.problem = problem(r).Detail
		}
		if a.remote == nil {
			a.remote = map[string]manifest{}
		}
		a.remote[ref] = m
	}
	return m.compare(images[0].RepoDigests)
}

type report struct {
	State    string
	Services map[string]imageCheck
}

func (a *app) checkStack(ctx context.Context, s stack) report {
	out := report{"Unknown", map[string]imageCheck{}}
	if s.Project == "" {
		return out
	}
	r := a.capture(ctx, s.compose("images", "--format", "json")...)
	images, err := rows[struct{ ID, Repository, Tag, ContainerName, Service string }](r.Output)
	rank := map[string]int{"Local": 1, "Up to date": 2, "Unknown": 3, "Update available": 4}
	best := 0
	for name, c := range s.services {
		ref := c.Image
		check := imageCheck{"Unknown", "No deployed image"}
		switch {
		case c.Build != nil || ref == "" || strings.Contains(ref, "@") || strings.HasPrefix(ref, "-") || !strings.Contains(filepath.Base(ref), ":"):
			check = imageCheck{"Local", ""}
		case r.Code != 0:
			check = problem(r)
		case err != nil:
			check = imageCheck{"Unknown", err.Error()}
		default:
			score := 0
			for _, img := range images {
				match := img.Service == name
				for _, ctr := range s.Containers {
					if ctr.Service == name && ctr.Name == img.ContainerName {
						match = true
					}
				}
				if !match && (img.Service != "" || img.Repository+":"+img.Tag != ref) {
					continue
				}
				v := a.checkImage(ctx, img.ID, ref)
				if rank[v.State] > score {
					check = v
					score = rank[v.State]
				}
			}
		}
		out.Services[name] = check
		if rank[check.State] > best {
			best = rank[check.State]
			out.State = check.State
		}
	}
	return out
}
func (a *app) checkImages(w http.ResponseWriter, r *http.Request) {
	if !a.busy.TryLock() {
		http.Error(w, "Another operation is running", 409)
		return
	}
	defer a.busy.Unlock()
	ctx := r.Context()
	var list []stack
	if name := r.PostFormValue("name"); name != "" {
		path, err := a.locate(name)
		if err != nil {
			http.Error(w, "Invalid stack", 400)
			return
		}
		list = []stack{a.inspect(ctx, name, path, true)}
	} else {
		var err error
		list, err = a.discover(ctx, true)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
	}
	for k, v := range a.remote {
		if !v.fresh(time.Now()) {
			delete(a.remote, k)
		}
	}
	if r.PostFormValue("force") == "true" {
		for _, s := range list {
			for _, c := range s.services {
				delete(a.remote, c.Image)
			}
		}
	}
	data := map[string]report{}
	for _, s := range list {
		data[s.Name] = a.checkStack(ctx, s)
	}
	respond(w, data)
}
