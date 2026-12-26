package main

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

type logWriter struct {
	ctx   context.Context
	lines chan string
}

func (l logWriter) Write(data []byte) (int, error) {
	select {
	case l.lines <- string(data):
		return len(data), nil
	case <-l.ctx.Done():
		return 0, l.ctx.Err()
	}
}

func (a *app) logs(w http.ResponseWriter, r *http.Request, sid string, user session) {
	name, id := r.URL.Query().Get("name"), r.URL.Query().Get("id")
	path, err := a.locate(name)
	if err != nil || id == "" {
		http.Error(w, "Invalid stack or container", 400)
		return
	}
	// Check membership again in case the stack was recreated.
	item := a.inspect(r.Context(), name, path, true)
	if item.Project == "" || item.Status.Code != 0 {
		http.Error(w, fmt.Sprintf("Docker (exit %d)\n%s%s", item.Status.Code, item.Status.Error, item.Status.Output), 502)
		return
	}
	found := false
	for _, c := range item.Containers {
		if c.ID == id {
			found = true
			break
		}
	}
	if !found {
		http.Error(w, "Container not found. Refresh the stack list.", 404)
		return
	}
	ctx, cancel := context.WithDeadline(r.Context(), user.expires)
	defer cancel()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	s := stream{w}
	s.send("connected", id)
	out := logWriter{ctx, make(chan string)}
	done := make(chan int, 1)
	go func() {
		done <- dockerCommand(ctx, out, out, "logs", "--timestamps", "--tail", "200", "--follow", id)
	}()
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			a.mu.Lock()
			valid := a.sessions[sid].signed
			a.mu.Unlock()
			if !valid {
				return
			}
			s.send("ping", nil)
		case msg := <-out.lines:
			s.send("log", msg)
		case code := <-done:
			s.send("done", code)
			return
		}
	}
}
