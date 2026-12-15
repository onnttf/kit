package telegram_test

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

	"github.com/onnttf/kit/telegram"
)

func TestSendRichMessage(t *testing.T) {
	for _, tc := range []struct {
		name string
		msg  telegram.RichMessage
		want string
	}{
		{name: "markdown", msg: telegram.RichMessage{ChatID: " chat ", Markdown: " # title\n"}, want: `{"chat_id":"chat","rich_message":{"markdown":" # title\n"}}`},
		{name: "html", msg: telegram.RichMessage{ChatID: " chat ", HTML: " <p>正文</p> "}, want: `{"chat_id":"chat","rich_message":{"html":" <p>正文</p> "}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if r.Host != "api.telegram.org" || r.Method != http.MethodPost || r.URL.EscapedPath() != "/bot123:fixture%2Ftoken/sendRichMessage" || r.Header.Get("Content-Type") != "application/json" {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL)
				}
				var payload map[string]any
				if err := json.UnmarshalRead(r.Body, &payload); err != nil {
					t.Error(err)
				}
				data, err := json.Marshal(payload, json.Deterministic(true))
				if err != nil || string(data) != tc.want {
					t.Errorf("payload = %s, error = %v, want %s", data, err, tc.want)
				}
				_, _ = io.WriteString(w, `{"ok":true}`)
			}))
			t.Cleanup(server.Close)
			client := newClient(t, server)
			if err := client.SendRichMessage(t.Context(), tc.msg); err != nil {
				t.Fatal(err)
			}
			if got := requests.Load(); got != 1 {
				t.Fatalf("requests = %d, want 1", got)
			}
		})
	}
}

func TestInvalidInputDoesNotSend(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("invalid input triggered a request")
	}))
	t.Cleanup(server.Close)
	client := newClient(t, server)
	for _, msg := range []telegram.RichMessage{
		{ChatID: " ", HTML: "<p>hello</p>"},
		{ChatID: "chat", Markdown: "\xff"},
		{ChatID: "chat"},
		{ChatID: "chat", Markdown: " "},
		{ChatID: "chat", HTML: "<p>hello</p>", Markdown: "hello"},
	} {
		if err := client.SendRichMessage(t.Context(), msg); !errors.Is(err, telegram.ErrInvalidMessage) {
			t.Errorf("SendRichMessage(%+v) = %v, want ErrInvalidMessage", msg, err)
		}
	}
	if _, err := telegram.New(" "); err == nil {
		t.Error("New accepted an empty bot token")
	}
}

func TestSendFailureDoesNotRetry(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{name: "rejected", status: 200, body: `{"ok":false,"error_code":400,"description":"chat not found"}`, want: `error_code=400 description="chat not found"`},
		{name: "false", status: 200, body: `{"ok":false}`, want: "ok=false"},
		{name: "description only", status: 400, body: `{"ok":false,"description":"invalid content"}`, want: `description="invalid content"`},
		{name: "gateway", status: 502, body: "bad gateway", want: "status=502"},
		{name: "missing ok", status: 200, body: `{}`, want: "ok is required"},
		{name: "forbidden", status: 403, body: `{"ok":false,"error_code":403,"description":"bot was blocked"}`, want: `status=403 error_code=403 description="bot was blocked"`},
		{name: "invalid JSON", status: 200, body: `{"ok":true}fixture/token`, want: "decode response"},
		{name: "redirect", status: 307, body: `{"ok":true}`, want: "status=307"},
		{name: "unavailable", status: 503, body: `{"ok":true}`, want: "status=503"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if tc.status == http.StatusTemporaryRedirect {
					w.Header().Set("Location", "/redirected")
				}
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			t.Cleanup(server.Close)
			err := newClient(t, server).SendRichMessage(t.Context(), telegram.RichMessage{ChatID: "chat", HTML: "<p>hello</p>"})
			if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "fixture/token") {
				t.Fatalf("error = %v, want %q without credentials", err, tc.want)
			}
			if got := requests.Load(); got != 1 {
				t.Fatalf("requests = %d, want 1", got)
			}
		})
	}
}

func TestCanceledSendPreservesCause(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("canceled request reached the server")
	}))
	t.Cleanup(server.Close)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := newClient(t, server).SendRichMessage(ctx, telegram.RichMessage{ChatID: "chat", Markdown: "hello"})
	if !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), context.Canceled.Error()) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if cause, ok := errors.AsType[*url.Error](err); !ok || !strings.Contains(cause.URL, "123:fixture%2Ftoken") || !strings.Contains(err.Error(), cause.Error()) {
		t.Fatal("expected the original request error")
	}
}

func TestTimeout(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	t.Cleanup(server.Close)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	err := newClient(t, server).SendRichMessage(ctx, telegram.RichMessage{ChatID: "chat", Markdown: "hello"})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want context.DeadlineExceeded", err)
	}
}

func TestTruncatedResponse(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	t.Cleanup(server.Close)
	err := newClient(t, server).SendRichMessage(t.Context(), telegram.RichMessage{ChatID: "chat", Markdown: "hello"})
	if err == nil || !strings.Contains(err.Error(), "decode response") {
		t.Fatalf("truncated response: %v", err)
	}
}

func newClient(t *testing.T, server *httptest.Server) *telegram.Client {
	t.Helper()
	httpClient := server.Client()
	transport := httpClient.Transport.(*http.Transport)
	transport.Proxy = nil
	transport.TLSClientConfig.ServerName = "example.com"
	transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}
	client, err := telegram.New(" 123:fixture/token ", telegram.WithHTTPClient(httpClient))
	if err != nil {
		t.Fatal(err)
	}
	return client
}
