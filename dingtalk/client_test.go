package dingtalk

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSend(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.UnmarshalRead(r.Body, &got); err != nil {
			t.Fatalf("Decode() error = %v", err)
		}
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
	}))
	defer srv.Close()

	client := New(srv.URL)
	if err := client.Send(t.Context(), NewText("done")); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if got["msgtype"] != "text" {
		t.Fatalf("payload = %v", got)
	}
}

func TestSendErrors(t *testing.T) {
	if err := New("").Send(t.Context(), NewText("x")); err == nil || !strings.Contains(err.Error(), "webhook is required") {
		t.Fatalf("empty webhook error = %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"errcode":1,"errmsg":"bad"}`))
	}))
	defer srv.Close()
	var apiErr *APIError
	err := New(srv.URL).Send(t.Context(), NewText("x"))
	if !errors.As(err, &apiErr) || apiErr.ErrCode != 1 || apiErr.ErrMsg != "bad" {
		t.Fatalf("rejected message error = %v", err)
	}
}

func TestWebhookDiagnostics(t *testing.T) {
	for _, tc := range []struct{ name, endpoint, secret string }{
		{"parse", "http://bad host/?access_token=private-token", "secret"},
		{"create", "http://bad host/?access_token=private-token", ""},
		{"send", "http://127.0.0.1:1/?access_token=private-token", "secret"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			err := New(tc.endpoint, WithSecret(tc.secret)).Send(ctx, NewText("test"))
			if err == nil || strings.Contains(err.Error(), "private-token") || strings.Contains(err.Error(), "sign=") {
				t.Fatal("expected a sanitized failure")
			}
			if u, ok := errors.AsType[*url.Error](err); !ok || u.URL != "" {
				t.Fatal("expected a URL error without a webhook")
			}
			if tc.name == "send" && !errors.Is(err, context.Canceled) {
				t.Fatal("lost cancellation")
			}
		})
	}
	e := &APIError{ErrCode: 42, ErrMsg: "private-token"}
	if e.Error() != "dingtalk: errcode=42" {
		t.Fatal("unexpected API diagnostic")
	}
}

func TestNewCreatesIndependentClients(t *testing.T) {
	first := New("https://example.com/a")
	second := New("https://example.com/b")
	if first.httpClient == second.httpClient {
		t.Fatal("clients share an http.Client")
	}

	configured := New("https://example.com/c", WithTimeout(time.Second))
	if configured.httpClient == second.httpClient {
		t.Fatal("WithTimeout reused the default client")
	}
	if configured.httpClient.Timeout != time.Second || second.httpClient.Timeout != defaultTimeout {
		t.Fatalf("timeouts = %v and %v, want %v and %v", configured.httpClient.Timeout, second.httpClient.Timeout, time.Second, defaultTimeout)
	}

	zero := New("https://example.com/d", WithTimeout(0))
	if zero.httpClient.Timeout != defaultTimeout {
		t.Fatalf("WithTimeout(0) timeout = %v, want %v", zero.httpClient.Timeout, defaultTimeout)
	}
}

func TestSignedEndpoint(t *testing.T) {
	endpoint, err := New("https://example.com/hook?access_token=x", WithSecret("secret")).endpoint()
	if err != nil {
		t.Fatalf("endpoint() error = %v", err)
	}
	if !strings.Contains(endpoint, "timestamp=") || !strings.Contains(endpoint, "sign=") {
		t.Fatalf("endpoint = %s", endpoint)
	}
}

func TestSendRequestDetailsAndSignedURL(t *testing.T) {
	var method, contentType string
	var query url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method = r.Method
		contentType = r.Header.Get("Content-Type")
		query = r.URL.Query()
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
	}))
	defer srv.Close()

	client := New(
		srv.URL+"?access_token=x",
		WithSecret("secret"),
		WithTimeout(time.Second),
	)
	if err := client.Send(t.Context(), NewText("done")); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if method != http.MethodPost || contentType != "application/json" {
		t.Fatalf("request method/content-type = %q/%q", method, contentType)
	}
	if query.Get("access_token") != "x" || query.Get("timestamp") == "" || query.Get("sign") == "" {
		t.Fatalf("signed query = %v", query)
	}
}

func TestSendErrorPaths(t *testing.T) {
	t.Run("nil message", func(t *testing.T) {
		if err := New("https://example.com").Send(t.Context(), nil); err == nil || !strings.Contains(err.Error(), "message is required") {
			t.Fatalf("Send(nil) error = %v", err)
		}
	})

	t.Run("payload error", func(t *testing.T) {
		err := New("https://example.com").Send(t.Context(), failingMessage{})
		if !errors.Is(err, ErrInvalidMessage) {
			t.Fatalf("Send(payload error) = %v", err)
		}
	})

	t.Run("http status", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "no", http.StatusInternalServerError)
		}))
		defer srv.Close()
		if err := New(srv.URL).Send(t.Context(), NewText("x")); err == nil || !strings.Contains(err.Error(), "unexpected response") {
			t.Fatalf("Send(status) error = %v", err)
		}
	})

	t.Run("invalid json response", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`not-json`))
		}))
		defer srv.Close()
		err := New(srv.URL).Send(t.Context(), NewText("x"))
		if err == nil || !strings.Contains(err.Error(), "decode response") {
			t.Fatalf("Send(invalid json) error = %v", err)
		}
	})

	t.Run("request failure", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		err := New("https://example.com").Send(ctx, NewText("x"))
		var transportErr *url.Error
		if !errors.Is(err, context.Canceled) || !errors.As(err, &transportErr) || !strings.Contains(err.Error(), "send request") {
			t.Fatalf("Send(canceled) error = %v", err)
		}
	})

	t.Run("response body read failure", func(t *testing.T) {
		client := New("https://example.com", WithHTTPClient(&http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Status:     "200 OK",
					Body:       io.NopCloser(errorReader{}),
					Request:    req,
				}, nil
			}),
		}))
		err := client.Send(t.Context(), NewText("x"))
		if err == nil || !strings.Contains(err.Error(), "read response") {
			t.Fatalf("Send(read body failure) error = %v", err)
		}
	})
}

func TestSendResponseCodes(t *testing.T) {
	for _, tt := range []struct {
		name    string
		body    string
		code    int
		wantErr bool
	}{
		{name: "numeric success", body: `{"errcode":0}`, code: 0},
		{name: "numeric rejection", body: `{"errcode":410100,"errmsg":"rate limited"}`, code: 410100},
		{name: "missing code", body: `{"errmsg":"ok"}`, wantErr: true},
		{name: "null code", body: `{"errcode":null}`, wantErr: true},
		{name: "null response", body: `null`, wantErr: true},
		{name: "quoted code", body: `{"errcode":"0"}`, wantErr: true},
		{name: "fractional code", body: `{"errcode":0.5}`, wantErr: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, tt.body)
			}))
			defer srv.Close()

			err := New(srv.URL).Send(t.Context(), NewText("test"))
			var apiErr *APIError
			switch {
			case tt.wantErr:
				if err == nil || errors.As(err, &apiErr) {
					t.Fatalf("Send() error = %v, want a decode error", err)
				}
			case tt.code == 0:
				if err != nil {
					t.Fatalf("Send() error = %v", err)
				}
			default:
				if !errors.As(err, &apiErr) || apiErr.ErrCode != tt.code || apiErr.ErrMsg != "rate limited" {
					t.Fatalf("Send() error = %v, want API error %d", err, tt.code)
				}
			}
		})
	}
}

func TestSendValidatesFullResponse(t *testing.T) {
	const success = `{"errcode":0,"errmsg":"ok"}`
	padding := strings.Repeat(" ", 4096)
	for _, tt := range []struct {
		name string
		body string
		want string
	}{
		{"valid JSON", success + padding, ""},
		{"trailing JSON", success + padding + `{"errcode":1}`, "decode response"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, tt.body)
			}))
			defer srv.Close()

			err := New(srv.URL).Send(t.Context(), NewText("test"))
			if tt.want == "" {
				if err != nil {
					t.Fatalf("Send() error = %v", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Send() error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestSendRejectsOversizedResponse(t *testing.T) {
	body := `{"errcode":0}` + strings.Repeat(" ", maxResponseBytes)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, body)
	}))
	defer srv.Close()

	err := New(srv.URL).Send(t.Context(), NewText("test"))
	if err == nil || !strings.Contains(err.Error(), "limit_bytes") {
		t.Fatalf("Send() error = %v, want the size limit", err)
	}
}

func TestSendHTTPErrorHidesResponseBody(t *testing.T) {
	const marker = "synthetic-response-body"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, marker, http.StatusBadGateway)
	}))
	defer srv.Close()

	err := New(srv.URL).Send(t.Context(), NewText("test"))
	var apiErr *APIError
	if err == nil || errors.As(err, &apiErr) {
		t.Fatalf("Send() error = %v, want an HTTP error", err)
	}
	if status, ok := errors.AsType[*HTTPError](err); !ok || status.StatusCode != http.StatusBadGateway {
		t.Fatalf("expected a typed HTTP 502 error, got %v", err)
	}
	if !strings.Contains(err.Error(), "502") {
		t.Fatalf("Send() error = %v, want status code", err)
	}
	if strings.Contains(err.Error(), marker) {
		t.Error("error contains the response body")
	}
}

type failingMessage struct{}

func (failingMessage) Payload() ([]byte, error) {
	return nil, ErrInvalidMessage
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

type errorReader struct{}

func (errorReader) Read([]byte) (int, error) {
	return 0, errors.New("read failed")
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
	for range 3 {
		if err := New(server.URL).Send(t.Context(), NewText("test")); err != nil {
			t.Fatal(err)
		}
	}
	if got := opened.Load(); got != 1 {
		t.Fatalf("opened %d connections, want 1", got)
	}
}

func TestWebhookRejectsEchoedCredentials(t *testing.T) {
	for _, body := range []string{
		`{"errcode":1,"errmsg":"private-token"}`,
		`{"errcode":"private-token"}`,
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, body)
		}))
		err := New(srv.URL+"?access_token=private-token").Send(t.Context(), NewText("test"))
		srv.Close()
		if err == nil || strings.Contains(err.Error(), "private-token") {
			t.Fatal("expected a sanitized failure")
		}
	}
}
