package main

import (
	"context"
	"net/http"
)

type operation struct {
	id     string
	cancel context.CancelFunc
}

func (a *app) beginOperation() (context.Context, func()) {
	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	a.active = &operation{token(), cancel}
	a.mu.Unlock()
	return ctx, func() {
		a.mu.Lock()
		a.active = nil
		a.mu.Unlock()
		cancel()
	}
}

func (a *app) operationStatus(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if r.Method == http.MethodPost {
		if a.active == nil || r.PostFormValue("id") != a.active.id {
			http.Error(w, "Operation already ended", 409)
			return
		}
		a.active.cancel()
		w.WriteHeader(204)
		return
	}
	id := ""
	if a.active != nil {
		id = a.active.id
	}
	respond(w, map[string]string{"id": id})
}

func finishOperation(ctx context.Context, s stream, summary map[string]string) {
	if ctx.Err() != nil {
		s.send("cancelled", true)
	}
	s.send("done", summary)
}
