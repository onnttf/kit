package dingtalk

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSendSignedMessage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
			t.Error("expected a JSON POST")
		}
		q := r.URL.Query()
		stamp := q.Get("timestamp")
		ms, err := strconv.ParseInt(stamp, 10, 64)
		if err != nil || time.Since(time.UnixMilli(ms)).Abs() > time.Minute {
			t.Error("expected current millisecond timestamp")
		}
		mac := hmac.New(sha256.New, []byte("secret"))
		_, _ = io.WriteString(mac, stamp+"\nsecret")
		if q.Get("access_token") != "test" || len(q["sign"]) != 1 || q.Get("sign") != base64.StdEncoding.EncodeToString(mac.Sum(nil)) {
			t.Error("incorrect token or signature")
		}
		var msg struct {
			Type string            `json:"msgtype"`
			Text map[string]string `json:"text"`
		}
		if err := json.UnmarshalRead(r.Body, &msg); err != nil || msg.Type != "text" || msg.Text["content"] != "done" {
			t.Errorf("unexpected request: %+v, %v", msg, err)
		}
		_, _ = io.WriteString(w, `{"errcode":0}`)
	}))
	defer server.Close()
	client := New(server.URL+"?access_token=test&sign=old", WithSecret("secret"))
	if err := client.Send(t.Context(), NewText("done")); err != nil {
		t.Fatal(err)
	}
}

func TestInvalidInputDoesNotSend(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("unexpected delivery") }))
	defer server.Close()
	if err := New("").Send(t.Context(), NewText("x")); err == nil {
		t.Fatal("accepted empty webhook")
	}
	for _, msg := range []Message{nil, (*Text)(nil), NewText("")} {
		if err := New(server.URL).Send(t.Context(), msg); !errors.Is(err, ErrInvalidMessage) {
			t.Fatalf("invalid message: %v", err)
		}
	}
}

func TestWebhookDiagnostics(t *testing.T) {
	for _, tc := range []struct{ name, endpoint, secret string }{
		{"signed", "http://bad host/?access_token=private-token", "secret"},
		{"unsigned", "http://bad host/?access_token=private-token", ""},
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
				t.Fatal("expected a URL error with the webhook removed")
			}
			if tc.name == "send" && !errors.Is(err, context.Canceled) {
				t.Fatal("lost cancellation")
			}
		})
	}
}

func TestDisconnectedWebhook(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	server.Close()
	err := New(server.URL+"?access_token=private-token", WithSecret("secret")).Send(t.Context(), NewText("test"))
	if err == nil || strings.Contains(err.Error(), "private-token") || strings.Contains(err.Error(), "sign=") {
		t.Fatal("expected a sanitized connection failure")
	}
	if _, ok := errors.AsType[*net.OpError](err); !ok {
		t.Fatal("lost the network failure")
	}
}

type sensitiveError struct{}

func (sensitiveError) Error() string { return "private-token" }

func (sensitiveError) Format(s fmt.State, _ rune) {
	_, _ = io.WriteString(s, "private-token")
}

func TestResponseReadPreservesCause(t *testing.T) {
	r, w := io.Pipe()
	defer func() { _ = r.Close() }()
	cause := &sensitiveError{}
	if err := w.CloseWithError(cause); err != nil {
		t.Fatal(err)
	}
	err := checkResponse(r)
	if !errors.Is(err, cause) || strings.Contains(err.Error(), "private-token") {
		t.Fatal("expected a sanitized read failure with its cause")
	}
}

func TestResponseReadFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = io.WriteString(w, "private-token")
	}))
	defer server.Close()
	err := New(server.URL).Send(t.Context(), NewText("test"))
	if !errors.Is(err, io.ErrUnexpectedEOF) || strings.Contains(err.Error(), "private-token") {
		t.Fatalf("truncated response: %v", err)
	}
}

func TestTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer server.Close()
	httpClient := server.Client()
	client := New(server.URL, WithHTTPClient(httpClient), WithTimeout(100*time.Millisecond))
	if err := client.Send(t.Context(), NewText("test")); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout: %v", err)
	}
	if httpClient.Timeout != 0 {
		t.Fatal("modified caller's HTTP client")
	}
}

func TestSendRejection(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, `{"errcode":410100,"errmsg":%q}`, r.URL.Query().Get("access_token"))
	}))
	defer server.Close()
	err := New(server.URL+"?access_token=private-token").Send(t.Context(), NewText("test"))
	api, ok := errors.AsType[*APIError](err)
	if !ok || api.ErrCode != 410100 || api.ErrMsg != "private-token" {
		t.Fatal("lost rejection details")
	}
	if err.Error() != "dingtalk: errcode=410100" {
		t.Fatal("unexpected rejection diagnostic")
	}
}

func TestInvalidResponse(t *testing.T) {
	for name, body := range map[string]string{
		"missing code":    `{"errmsg":"ok"}`,
		"null code":       `{"errcode":null}`,
		"null response":   `null`,
		"quoted code":     `{"errcode":"0"}`,
		"fractional code": `{"errcode":0.5}`,
		"trailing JSON":   `{"errcode":0}` + strings.Repeat(" ", 4096) + `{"errcode":1}`,
	} {
		t.Run(name, func(t *testing.T) {
			err := checkResponse(strings.NewReader(body))
			if err == nil || !strings.Contains(err.Error(), "decode response") {
				t.Fatalf("expected a decode error, got %v", err)
			}
		})
	}
	err := checkResponse(strings.NewReader(`{"errcode":"private-token"}`))
	if _, ok := errors.AsType[*json.SemanticError](err); !ok || strings.Contains(err.Error(), "private-token") {
		t.Fatal("expected a sanitized JSON error with its cause")
	}
}

func TestResponseLimit(t *testing.T) {
	const success = `{"errcode":0}`
	body := success + strings.Repeat(" ", maxResponseBytes-len(success))
	if err := checkResponse(strings.NewReader(body)); err != nil {
		t.Fatalf("at limit: %v", err)
	}
	if err := checkResponse(strings.NewReader(body + " ")); err == nil || !strings.Contains(err.Error(), "limit_bytes") {
		t.Fatalf("one byte over limit: %v", err)
	}
}

func TestSendNon2xxHidesResponseBody(t *testing.T) {
	var attempts atomic.Int32
	const marker = "synthetic-response-body"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempts.Add(1)
		http.Error(w, marker, http.StatusBadGateway)
	}))
	defer srv.Close()

	err := New(srv.URL).Send(t.Context(), NewText("test"))
	var apiErr *APIError
	if err == nil || errors.As(err, &apiErr) {
		t.Fatalf("Send() error = %v, want an HTTP error", err)
	}
	if attempts.Load() != 1 {
		t.Fatal("unexpected retry")
	}
	if !strings.Contains(err.Error(), "502") {
		t.Fatalf("Send() error = %v, want status code", err)
	}
	if strings.Contains(err.Error(), marker) {
		t.Error("error contains the response body")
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
	for range 3 {
		if err := New(server.URL).Send(t.Context(), NewText("test")); err != nil {
			t.Fatal(err)
		}
	}
	if got := opened.Load(); got != 1 {
		t.Fatalf("opened %d connections, want 1", got)
	}
}
