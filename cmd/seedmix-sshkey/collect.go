package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/lnd3/seedmix"
)

//go:embed page.html
var pageHTML string

// collectMouse serves a page on 127.0.0.1 where the user moves the mouse
// (or a finger) and returns their input. The page posts events with a
// token only it was given; the Host header must be this machine, so a
// site that points its own name at 127.0.0.1 can't use it either.
func collectMouse(ctx context.Context, out io.Writer) (*seedmix.Input, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	port := ln.Addr().(*net.TCPAddr).Port
	token := seedmix.NewBrowserToken()
	path := "/" + token[:16] + "/"

	pool := seedmix.NewPointerPool()
	done := make(chan *seedmix.Input, 1)

	hostOK := func(r *http.Request) bool {
		h, p, err := net.SplitHostPort(r.Host)
		return err == nil && p == fmt.Sprint(port) && (h == "127.0.0.1" || h == "localhost")
	}
	authed := func(w http.ResponseWriter, r *http.Request) bool {
		if !hostOK(r) {
			http.Error(w, "wrong host", http.StatusForbidden)
			return false
		}
		if err := seedmix.CheckBrowserRequest(r, token); err != nil {
			http.Error(w, err.Error(), http.StatusForbidden)
			return false
		}
		return true
	}
	reply := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
		if !hostOK(r) || r.URL.Path != path {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'")
		w.Header().Set("X-Frame-Options", "DENY")
		page := strings.Replace(pageHTML, "/*COLLECTOR*/", string(seedmix.CollectorJS), 1)
		page = strings.Replace(page, "%TOKEN%", token, 1)
		io.WriteString(w, page)
	})
	mux.HandleFunc("POST "+path+"events", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, seedmix.MaxBrowserBody+1))
		if err == nil {
			err = pool.AddBrowserEvents(body)
		}
		clear(body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		reply(w, map[string]any{"progress": pool.Progress()})
	})
	mux.HandleFunc("POST "+path+"done", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		switch err := pool.Ready(); err {
		case nil:
			in, err := pool.Sum()
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			done <- in
			reply(w, map[string]any{"done": true})
		case seedmix.ErrTooRegular:
			reply(w, map[string]any{"message": "Too regular. Keep moving, more randomly: change direction and speed."})
		case seedmix.ErrNotEnough:
			reply(w, map[string]any{"message": "Not quite enough yet. Keep moving."})
		default:
			http.Error(w, err.Error(), http.StatusConflict)
		}
	})

	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(ln)
	defer srv.Close()

	fmt.Fprintf(out, "Open this page and move your mouse (or finger) randomly over the box:\n\n  http://127.0.0.1:%d%s\n\n(It runs only on this machine. Ctrl-C cancels.)\n", port, path)
	select {
	case in := <-done:
		time.Sleep(200 * time.Millisecond) // let the page get its answer
		return in, nil
	case <-ctx.Done():
		pool.Discard()
		return nil, errors.New("cancelled")
	}
}
