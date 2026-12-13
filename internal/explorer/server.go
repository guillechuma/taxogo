// Package explorer serves the private, read-only browser adapter for a single index.
package explorer

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/guillechuma/taxogo/internal/output"
	"github.com/guillechuma/taxogo/internal/storage"
	"github.com/guillechuma/taxogo/internal/taxonomy"
)

type Server struct {
	Index   *storage.Index
	Start   taxonomy.ID
	Version string
	Assets  fs.FS
}

func (s *Server) Serve(ctx context.Context, listener net.Listener) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	srv := http.Server{
		Handler: s.handler(listener.Addr().String()), BaseContext: func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second,
		IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10,
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		<-ctx.Done()
		stop, release := context.WithTimeout(context.Background(), 3*time.Second)
		defer release()
		if srv.Shutdown(stop) != nil {
			srv.Close()
		}
	}()
	err := srv.Serve(listener)
	cancel()
	<-done
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (s *Server) handler(host string) http.Handler {
	slots := make(chan struct{}, 8)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; font-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'; form-action 'none'")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-store")
		origin := r.Header.Get("Origin")
		site := r.Header.Get("Sec-Fetch-Site")
		if r.Host != host || origin != "" && origin != "http://"+host || site != "" && site != "none" && site != "same-origin" {
			http.Error(w, "Forbidden", 403)
			return
		}
		if r.Method != "GET" {
			h.Set("Allow", "GET")
			http.Error(w, "Read only", 405)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			name := strings.TrimPrefix(r.URL.Path, "/")
			if name == "" {
				name = "index.html"
			}
			if (name != "index.html" && !strings.HasPrefix(name, "assets/")) || !fs.ValidPath(name) {
				http.NotFound(w, r)
				return
			}
			data, err := fs.ReadFile(s.Assets, name)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
			return
		}
		pin := s.Index.Snapshot
		if r.Header.Get("X-Taxogo-Snapshot") != pin {
			issue(w, pin, 409, "SNAPSHOT_MISMATCH", "Reopen the original pinned snapshot.")
			return
		}
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			issue(w, pin, 503, "DB_BUSY", "Too many requests. Try again.")
			return
		}
		q, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil {
			issue(w, pin, 400, "USAGE", invalid.Error())
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		res, err := s.query(ctx, strings.TrimPrefix(r.URL.Path, "/api/"), q)
		if err != nil {
			cause := err
			var input *taxonomy.InputError
			if errors.As(err, &input) {
				cause = input.Err
			}
			switch cause {
			case invalid:
				issue(w, pin, 400, "USAGE", err.Error())
			case invalidName:
				issue(w, pin, 400, "INVALID_NAME", err.Error())
			case taxonomy.ErrConnectionLimit:
				issue(w, pin, 400, "TREE_LIMIT", "The full connection exceeds 1,000 nodes. Remove a taxon to try again.")
			case taxonomy.ErrInvalid:
				issue(w, pin, 400, "INVALID_TAXID", err.Error())
			case taxonomy.ErrDeleted:
				issue(w, pin, 404, "DELETED_TAXID", err.Error())
			case taxonomy.ErrUnknown:
				issue(w, pin, 404, "UNKNOWN_TAXID", err.Error())
			case storage.ErrCorrupt, taxonomy.ErrHierarchy:
				issue(w, pin, 500, "INDEX_CORRUPT", "Check the installed index.")
			default:
				issue(w, pin, 500, "IO_ERROR", "Could not read the pinned snapshot.")
			}
			return
		}
		if res.bundle != nil {
			h.Set("Content-Type", "application/zip")
			h.Set("Content-Disposition", `attachment; filename="selection.zip"`)
			if err := res.bundle(w); err != nil {
				panic(http.ErrAbortHandler)
			}
			return
		}
		if res.newick != "" {
			h.Set("Content-Type", "text/plain; charset=utf-8")
			w.Write([]byte(res.newick))
			return
		}
		h.Set("Content-Type", "application/json")
		output.JSON(w, res.envelope)
	})
}

func issue(w http.ResponseWriter, pin string, status int, code, message string) {
	obj := output.Envelope(pin)
	obj["error"] = output.Object{"code": code, "message": message, "retryable": status == 503}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	output.JSON(w, obj)
}
