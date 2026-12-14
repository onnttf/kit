package download

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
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

func TestClientReuseAndStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "no", http.StatusTeapot)
	}))
	defer srv.Close()

	client := New(WithTimeout(time.Second))
	if _, err := client.Bytes(t.Context(), srv.URL); !errors.Is(err, ErrUnexpectedStatus) {
		t.Fatalf("Bytes(status) error = %v", err)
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

	for _, rawURL := range []string{"", "://bad", "mailto:a@example.com", "http://"} {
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
	if _, err := Bytes(ctx, "https://example.com"); err == nil || !strings.Contains(err.Error(), "download: send request") {
		t.Fatalf("Bytes(canceled) error = %v", err)
	}
}

func TestBytesAllowsExactlyMaxBytes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("abc"))
	}))
	defer srv.Close()

	got, err := Bytes(t.Context(), srv.URL, WithMaxBytes(3))
	if err != nil {
		t.Fatalf("Bytes(exact max) error = %v", err)
	}
	if string(got) != "abc" {
		t.Fatalf("Bytes(exact max) = %q", got)
	}
}

func TestBytesAllowsLargestMaxBytes(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "payload")
	}))
	defer srv.Close()

	got, err := Bytes(t.Context(), srv.URL, WithMaxBytes(math.MaxInt64))
	if err != nil || string(got) != "payload" {
		t.Fatalf("Bytes(MaxInt64) = %q, %v", got, err)
	}
}

func TestFileFailedOverwritePreservesOriginal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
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

func TestNewCreatesIndependentClients(t *testing.T) {
	first := New()
	second := New()
	if first.httpClient == second.httpClient {
		t.Fatal("clients share an http.Client")
	}

	configured := New(WithTimeout(time.Second))
	if configured.httpClient == second.httpClient {
		t.Fatal("WithTimeout reused the default client")
	}
	if configured.httpClient.Timeout != time.Second || second.httpClient.Timeout != defaultTimeout {
		t.Fatalf("timeouts = %v and %v, want %v and %v", configured.httpClient.Timeout, second.httpClient.Timeout, time.Second, defaultTimeout)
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
	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host != "example.com" {
			return nil, fmt.Errorf("unexpected host %s", req.URL.Host)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader("custom")),
			Request:    req,
		}, nil
	})
	client := New(WithHTTPClient(&http.Client{Transport: transport}), WithTimeout(time.Second))
	got, err := client.Bytes(t.Context(), "https://example.com/file")
	if err != nil {
		t.Fatalf("Bytes(custom client) error = %v", err)
	}
	if string(got) != "custom" {
		t.Fatalf("Bytes(custom client) = %q", got)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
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
