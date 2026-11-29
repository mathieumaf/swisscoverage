package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeDatabase struct{ err error }

func (f fakeDatabase) Ping(context.Context) error { return f.err }

func TestProbes(t *testing.T) {
	api := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})
	var log strings.Builder
	logger := slog.New(slog.NewTextHandler(&log, nil))
	down := fakeDatabase{err: errors.New("connection refused by db.internal:5432")}

	for _, test := range []struct {
		database     pinger
		method, path string
		status       int
		body         string
	}{
		{fakeDatabase{}, http.MethodGet, "/livez", http.StatusOK, "ok\n"},
		{down, http.MethodGet, "/livez", http.StatusOK, "ok\n"},
		// The server drops the body of an answer to HEAD; the recorder keeps it.
		{fakeDatabase{}, http.MethodHead, "/livez", http.StatusOK, "ok\n"},
		{fakeDatabase{}, http.MethodGet, "/readyz", http.StatusOK, "ok\n"},
		{down, http.MethodGet, "/readyz", http.StatusServiceUnavailable, "the database does not answer\n"},
		// Everything else is the API's.
		{fakeDatabase{}, http.MethodPost, "/livez", http.StatusTeapot, ""},
		{fakeDatabase{}, http.MethodGet, "/livez/", http.StatusTeapot, ""},
		{fakeDatabase{}, http.MethodGet, "/v1/snapshots", http.StatusTeapot, ""},
	} {
		recorder := httptest.NewRecorder()
		withProbes(api, test.database, logger).ServeHTTP(recorder,
			httptest.NewRequest(test.method, test.path, nil))
		response := recorder.Result()
		body, _ := io.ReadAll(response.Body)
		if response.StatusCode != test.status || string(body) != test.body {
			t.Errorf("%s %s: got %d %q, want %d %q",
				test.method, test.path, response.StatusCode, body, test.status, test.body)
		}
		if test.status != http.StatusTeapot && response.Header.Get("Cache-Control") != "no-store" {
			t.Errorf("%s %s: got Cache-Control %q, want no-store",
				test.method, test.path, response.Header.Get("Cache-Control"))
		}
	}
	if !strings.Contains(log.String(), "db.internal") {
		t.Errorf("the log does not say why the database is not ready: %q", log.String())
	}
}
