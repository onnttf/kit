package download

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestBytes(t *testing.T) {
	var header string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header = r.Header.Get("X-Test")
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	got, err := Bytes(t.Context(), srv.URL, WithHeader("X-Test", "yes"))
	if err != nil {
		t.Fatalf("Bytes() error = %v", err)
	}
	if string(got) != "ok" || header != "yes" {
		t.Fatalf("Bytes() = %q, header %q", got, header)
	}
}

func TestBytesErrors(t *testing.T) {
	if _, err := Bytes(t.Context(), "ftp://example.com"); !errors.Is(err, ErrInvalidURL) {
		t.Fatalf("invalid url error = %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("too large"))
	}))
	defer srv.Close()
	if _, err := Bytes(t.Context(), srv.URL, WithMaxBytes(2)); !errors.Is(err, ErrTooLarge) || !strings.Contains(err.Error(), "limit_bytes=2") {
		t.Fatalf("too large error = %v", err)
	}
}

func TestFile(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("file"))
	}))
	defer srv.Close()

	path := filepath.Join(t.TempDir(), "nested", "out.txt")
	if err := File(t.Context(), srv.URL, path); err != nil {
		t.Fatalf("File() error = %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if string(data) != "file" {
		t.Fatalf("file data = %q", data)
	}
	if err := File(t.Context(), srv.URL, path); !errors.Is(err, ErrExists) {
		t.Fatalf("File(existing) error = %v", err)
	}
	if err := File(t.Context(), srv.URL, path, WithOverwrite(true)); err != nil {
		t.Fatalf("File(overwrite) error = %v", err)
	}
}

func TestBytesDefaultOptionsAndInvalidURLs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	got, err := New(
		WithHeader("", "ignored"),
		WithTimeout(0),
		WithMaxBytes(0),
	).Bytes(t.Context(), srv.URL)
	if err != nil {
		t.Fatalf("Bytes() error = %v", err)
	}
	if string(got) != "ok" {
		t.Fatalf("Bytes() = %q", got)
	}

	for _, rawURL := range []string{"", "://bad", "mailto:a@example.com", "http://", "http://:80/path"} {
		t.Run(rawURL, func(t *testing.T) {
			_, err := Bytes(t.Context(), rawURL)
			if !errors.Is(err, ErrInvalidURL) {
				t.Fatalf("Bytes(%q) error = %v", rawURL, err)
			}
		})
	}
}

func TestBytesStatusAndRequestFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, strings.Repeat("x", 8192), http.StatusTeapot)
	}))
	defer srv.Close()
	if _, err := Bytes(t.Context(), srv.URL); !errors.Is(err, ErrUnexpectedStatus) {
		t.Fatalf("Bytes(status) error = %v", err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Bytes(ctx, srv.URL+"?token=private-token"); !errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "private-token") {
		t.Fatalf("Bytes(canceled) error = %v", err)
	}
}

func TestBytesAllowsSizeLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "abc")
	}))
	defer srv.Close()
	for _, limit := range []int64{3, math.MaxInt64} {
		got, err := Bytes(t.Context(), srv.URL, WithMaxBytes(limit))
		if err != nil || string(got) != "abc" {
			t.Fatalf("limit %d: got %q, %v", limit, got, err)
		}
	}
}

func TestFileFailedOverwritePreservesOriginal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.(http.Flusher).Flush()
		_, _ = io.WriteString(w, "new!")
	}))
	defer srv.Close()

	dir := t.TempDir()
	path := filepath.Join(dir, "out.txt")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := File(t.Context(), srv.URL, path, WithOverwrite(true), WithMaxBytes(3)); !errors.Is(err, ErrTooLarge) || !strings.Contains(err.Error(), "limit_bytes=3") {
		t.Fatalf("File(over limit) error = %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "old" {
		t.Fatalf("original file = %q, %v", data, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("destination directory entries = %v, %v", entries, err)
	}
	if err := File(t.Context(), srv.URL, path, WithOverwrite(true), WithMaxBytes(4)); err != nil {
		t.Fatalf("File(retry) error = %v", err)
	}
	data, err = os.ReadFile(path)
	if err != nil || string(data) != "new!" {
		t.Fatalf("replacement file = %q, %v", data, err)
	}
}

func TestFileEdgeCases(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("0123456789"))
	}))
	defer srv.Close()

	if err := File(t.Context(), srv.URL, ""); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("File(empty path) error = %v", err)
	}

	tooLarge := filepath.Join(t.TempDir(), "too-large.txt")
	if err := File(t.Context(), srv.URL, tooLarge, WithMaxBytes(3)); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("File(too large) error = %v", err)
	}
	if _, err := os.Stat(tooLarge); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("too-large target exists, stat err = %v", err)
	}

	path := filepath.Join(t.TempDir(), "out.txt")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatalf("WriteFile(old) error = %v", err)
	}
	if err := File(t.Context(), srv.URL, path, WithOverwrite(true)); err != nil {
		t.Fatalf("File(overwrite existing) error = %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(overwritten) error = %v", err)
	}
	if string(data) != "0123456789" {
		t.Fatalf("overwritten data = %q", data)
	}
}

func TestFileOverwriteDoesNotReplaceDirectory(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("file"))
	}))
	defer srv.Close()

	path := filepath.Join(t.TempDir(), "target")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatalf("Mkdir() error = %v", err)
	}

	if err := File(t.Context(), srv.URL, path, WithOverwrite(true)); err == nil {
		t.Fatal("File(overwrite directory) error = nil")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat(target directory) error = %v", err)
	}
	if !info.IsDir() {
		t.Fatalf("target is not a directory: %v", info.Mode())
	}
}

func TestCustomHTTPClientAndTimeout(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			<-r.Context().Done()
			return
		}
		_, _ = io.WriteString(w, "ok")
	}))
	defer server.Close()
	httpClient := server.Client()
	client := New(WithHTTPClient(httpClient), WithTimeout(100*time.Millisecond))
	if _, err := client.Bytes(t.Context(), server.URL+"/slow"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout: %v", err)
	}
	if httpClient.Timeout != 0 {
		t.Fatal("changed caller's timeout")
	}
	if got, err := client.Bytes(t.Context(), server.URL); err != nil || string(got) != "ok" {
		t.Fatalf("after timeout: %q, %v", got, err)
	}
}

func TestDefaultConnectionReuse(t *testing.T) {
	var opened atomic.Int32
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"errcode":0}`)
	}))
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			opened.Add(1)
		}
	}
	server.Start()
	defer server.Close()
	for range 2 {
		if _, err := Bytes(t.Context(), server.URL); err != nil {
			t.Fatal(err)
		}
	}
	if err := File(t.Context(), server.URL, filepath.Join(t.TempDir(), "file")); err != nil {
		t.Fatal(err)
	}
	if got := opened.Load(); got != 1 {
		t.Fatalf("opened %d connections, want 1", got)
	}
}

func TestInvalidURLPreservesCause(t *testing.T) {
	_, err := Bytes(t.Context(), "http://bad host/?token=private-token")
	var cause *url.Error
	if !errors.Is(err, ErrInvalidURL) || !errors.As(err, &cause) || strings.Contains(err.Error(), "private-token") {
		t.Fatal("expected a sanitized invalid URL error with the parse cause")
	}
}

func TestSizeLimitWithoutContentLength(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.(http.Flusher).Flush()
		_, _ = io.WriteString(w, "abc")
	}))
	defer srv.Close()
	if _, err := Bytes(t.Context(), srv.URL, WithMaxBytes(2)); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("above limit: %v", err)
	}
	if got, err := Bytes(t.Context(), srv.URL, WithMaxBytes(3)); err != nil || string(got) != "abc" {
		t.Fatalf("at limit: %q, %v", got, err)
	}
}

func TestOversizedHeaderRejectedBeforeReading(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "999999999")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	if _, err := Bytes(t.Context(), server.URL, WithMaxBytes(1024)); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("oversized header: %v", err)
	}
}
