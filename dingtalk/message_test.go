package dingtalk

import (
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPayloads(t *testing.T) {
	messages := []Message{
		NewText("text"),
		NewMarkdown("title", "text"),
		NewLink("title", "text", "https://example.com"),
		NewSingleActionCard("title", "text", "go", "https://example.com"),
		NewMultiActionCard("title", "text", []ActionCardButton{{Title: "go", ActionURL: "https://example.com"}}),
		NewFeedCard([]FeedLink{{Title: "go", MessageURL: "https://example.com", PicURL: "https://example.com/a.png"}}),
	}
	for _, msg := range messages {
		data, err := msg.Payload()
		if err != nil {
			t.Fatalf("%T Payload() error = %v", msg, err)
		}
		var probe map[string]any
		if err := json.Unmarshal(data, &probe); err != nil || probe["msgtype"] == nil {
			t.Fatalf("%T payload = %s, error = %v", msg, data, err)
		}
	}
}

func TestPayloadValidationErrors(t *testing.T) {
	tests := []struct {
		name    string
		message Message
	}{
		{name: "empty text", message: NewText("")},
		{name: "empty markdown title", message: NewMarkdown("", "text")},
		{name: "empty markdown text", message: NewMarkdown("title", "")},
		{name: "empty link title", message: NewLink("", "text", "https://example.com")},
		{name: "empty link text", message: NewLink("title", "", "https://example.com")},
		{name: "empty link url", message: NewLink("title", "text", "")},
		{name: "nil typed text", message: (*Text)(nil)},
		{name: "nil typed markdown", message: (*Markdown)(nil)},
		{name: "nil typed link", message: (*Link)(nil)},
		{name: "nil typed action card", message: (*ActionCard)(nil)},
		{name: "nil typed feed card", message: (*FeedCard)(nil)},
		{
			name: "empty action card title",
			message: NewSingleActionCard(
				"",
				"text",
				"go",
				"https://example.com",
			),
		},
		{
			name: "empty action card text",
			message: NewSingleActionCard(
				"title",
				"",
				"go",
				"https://example.com",
			),
		},
		{name: "empty feed card", message: NewFeedCard(nil)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.message.Payload()
			if !errors.Is(err, ErrInvalidMessage) {
				t.Fatalf("Payload() error = %v", err)
			}
		})
	}
}

func TestPayloadFields(t *testing.T) {
	text := NewText("hello")
	text.At = At{Mobiles: []string{"138"}, UserIDs: []string{"u1"}, All: true}
	data, err := text.Payload()
	if err != nil {
		t.Fatalf("Text Payload() error = %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("Unmarshal(text) error = %v", err)
	}
	if got["msgtype"] != "text" || got["at"] == nil {
		t.Fatalf("text payload = %s", data)
	}

	card := NewMultiActionCard(
		"title",
		"text",
		[]ActionCardButton{{Title: "go", ActionURL: "https://example.com"}},
	)
	card.ButtonVertical = true
	data, err = card.Payload()
	if err != nil {
		t.Fatalf("ActionCard Payload() error = %v", err)
	}
	if !strings.Contains(string(data), `"btnOrientation":"0"`) {
		t.Fatalf("vertical card payload = %s", data)
	}
	card.ButtonVertical = false
	data, err = card.Payload()
	if err != nil || !strings.Contains(string(data), `"btnOrientation":"1"`) {
		t.Fatalf("horizontal card payload = %s, error = %v", data, err)
	}
}

func TestConstructorsCopySlices(t *testing.T) {
	buttons := []ActionCardButton{{Title: "old", ActionURL: "https://example.com"}}
	card := NewMultiActionCard("title", "text", buttons)
	buttons[0].Title = "new"
	if card.Buttons[0].Title != "old" {
		t.Fatalf("NewMultiActionCard did not copy buttons: %+v", card.Buttons)
	}

	links := []FeedLink{{
		Title:      "old",
		MessageURL: "https://example.com",
		PicURL:     "https://example.com/a.png",
	}}
	feed := NewFeedCard(links)
	links[0].Title = "new"
	if feed.Links[0].Title != "old" {
		t.Fatalf("NewFeedCard did not copy links: %+v", feed.Links)
	}
}

func TestLinkPayloadFields(t *testing.T) {
	msg := NewLink("title", "text", "https://example.com/page")
	msg.PicURL = "https://example.com/image.png"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var got struct {
			MsgType string            `json:"msgtype"`
			Link    map[string]string `json:"link"`
		}
		if err := json.UnmarshalRead(r.Body, &got); err != nil {
			t.Errorf("decode link request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if got.MsgType != "link" || len(got.Link) != 4 || got.Link["title"] != msg.Title ||
			got.Link["text"] != msg.Text || got.Link["messageUrl"] != msg.MessageURL || got.Link["picUrl"] != msg.PicURL {
			t.Errorf("link payload = %+v", got)
		}
		_, _ = io.WriteString(w, `{"errcode":0}`)
	}))
	defer srv.Close()

	if err := New(srv.URL).Send(t.Context(), msg); err != nil {
		t.Fatalf("Send(link) error = %v", err)
	}
}
