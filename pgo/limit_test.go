package pgo

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSearchDownloadMergeLargeLimit(t *testing.T) {
	fixture, err := os.ReadFile("testdata/grpc-anon.pprof")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	file, err := zw.Create("cpu.pprof")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(fixture); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	var downloads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/unstable/profiles/list":
			item := `{"id":"event","attributes":{"id":"profile","timestamp":"2026-01-01T00:00:00Z"}}`
			io.WriteString(w, `{"data":[`+strings.Repeat(item+",", 30)+item+`]}`)
		case strings.HasPrefix(r.URL.Path, "/api/ui/profiling/profiles/"):
			downloads.Add(1)
			w.Write(buf.Bytes())
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := &Client{concurrency: make(chan struct{}, maxConcurrency), baseURL: server.URL, httpClient: server.Client()}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	merged, err := SearchDownloadMerge(context.Background(), log, client, []SearchQuery{{Limit: 31}})
	if err != nil {
		t.Fatal(err)
	}
	if downloads.Load() != 31 || merged.Samples() == 0 {
		t.Fatalf("downloads=%d, samples=%d", downloads.Load(), merged.Samples())
	}
}
