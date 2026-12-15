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
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "oapi.dingtalk.com" || r.Method != http.MethodPost || r.URL.Path != "/robot/send" || r.Header.Get("Content-Type") != "application/json" {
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
		if q.Get("access_token") != "test+token" || len(q["sign"]) != 1 || q.Get("sign") != base64.StdEncoding.EncodeToString(mac.Sum(nil)) {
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
	client := newTestClient(t, server, "test+token", WithSecret("secret"))
	if err := client.Send(t.Context(), NewText("done")); err != nil {
		t.Fatal(err)
	}
}

func TestInvalidInputDoesNotSend(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("unexpected delivery") }))
	defer server.Close()
	client := newTestClient(t, server, "test")
	for _, msg := range []Message{nil, (*Text)(nil), NewText("")} {
		if err := client.Send(t.Context(), msg); !errors.Is(err, ErrInvalidMessage) {
			t.Fatalf("invalid message: %v", err)
		}
	}
}

func TestCanceledSendDiagnostics(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("unexpected delivery") }))
	t.Cleanup(server.Close)
	client := newTestClient(t, server, "private-token", WithSecret("secret"))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := client.Send(ctx, NewText("test"))
	if !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), context.Canceled.Error()) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	if u, ok := errors.AsType[*url.Error](err); !ok || !strings.Contains(u.URL, "access_token=private-token") || !strings.Contains(u.URL, "sign=") || !strings.Contains(err.Error(), u.Error()) {
		t.Fatal("expected the original signed webhook in the URL error")
	}
}

func TestDisconnectedWebhook(t *testing.T) {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	client := newTestClient(t, server, "private-token", WithSecret("secret"))
	server.Close()
	err := client.Send(t.Context(), NewText("test"))
	if _, ok := errors.AsType[*net.OpError](err); !ok {
		t.Fatal("lost the network failure")
	}
}

func TestTruncatedResponse(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = io.WriteString(w, `{"errcode":0}`)
	}))
	defer server.Close()
	err := newTestClient(t, server, "test").Send(t.Context(), NewText("test"))
	if !errors.Is(err, io.ErrUnexpectedEOF) || !strings.Contains(err.Error(), io.ErrUnexpectedEOF.Error()) {
		t.Fatalf("truncated response: %v", err)
	}
}

func TestTimeout(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer server.Close()
	client := newTestClient(t, server, "test")
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if err := client.Send(ctx, NewText("test")); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout: %v", err)
	}
}

func TestSendRejection(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, `{"errcode":410100,"errmsg":%q}`, r.URL.Query().Get("access_token"))
	}))
	defer server.Close()
	err := newTestClient(t, server, "private-token").Send(t.Context(), NewText("test"))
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
		"invalid code":    `{"errcode":"private-token"}`,
		"fractional code": `{"errcode":0.5}`,
		"trailing JSON":   `{"errcode":0}` + strings.Repeat(" ", 4096) + `{"errcode":1}`,
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, body)
			}))
			t.Cleanup(server.Close)
			client := newTestClient(t, server, "test")
			err := client.Send(t.Context(), NewText("test"))
			if err == nil || !strings.Contains(err.Error(), "decode response") {
				t.Fatalf("expected a decode error, got %v", err)
			}
			if name == "invalid code" {
				if _, ok := errors.AsType[*json.SemanticError](err); !ok || strings.Contains(err.Error(), "private-token") {
					t.Fatal("expected a JSON error with its cause")
				}
			}
		})
	}
}

func TestNewRequiresToken(t *testing.T) {
	if _, err := New(" "); err == nil {
		t.Error("New accepted an empty token")
	}
}

func TestSendNon2xxHidesResponseBody(t *testing.T) {
	var attempts atomic.Int32
	const marker = "synthetic-response-body"
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempts.Add(1)
		http.Error(w, marker, http.StatusBadGateway)
	}))
	defer srv.Close()

	err := newTestClient(t, srv, "test").Send(t.Context(), NewText("test"))
	if _, api := errors.AsType[*APIError](err); err == nil || api {
		t.Fatalf("Send() error = %v, want an HTTP error", err)
	}
	if attempts.Load() != 1 {
		t.Fatal("unexpected retry")
	}
	if !strings.Contains(err.Error(), "status=502") {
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
	server.StartTLS()
	defer server.Close()
	client := newTestClient(t, server, "test")
	for range 3 {
		if err := client.Send(t.Context(), NewText("test")); err != nil {
			t.Fatal(err)
		}
	}
	if got := opened.Load(); got != 1 {
		t.Fatalf("opened %d connections, want 1", got)
	}
}

func newTestClient(t *testing.T, server *httptest.Server, accessToken string, opts ...Option) *Client {
	t.Helper()
	httpClient := server.Client()
	transport := httpClient.Transport.(*http.Transport)
	transport.Proxy = nil
	transport.TLSClientConfig.ServerName = "127.0.0.1"
	transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}
	client, err := New(accessToken, append(opts, WithHTTPClient(httpClient))...)
	if err != nil {
		t.Fatal(err)
	}
	return client
}
