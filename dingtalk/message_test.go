package dingtalk

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestPayloads(t *testing.T) {
	text := NewText("你好")
	text.At = At{Mobiles: []string{"138"}, UserIDs: []string{"u1"}, All: true}
	markdown := NewMarkdown("title", "body")
	markdown.At.All = true
	link := NewLink("title", "body", "url")
	link.PicURL = "pic"
	multi := NewMultiActionCard("title", "body", []ActionCardButton{{Title: "go", ActionURL: "url"}})
	multi.ButtonVertical = true
	for _, tc := range []struct {
		msg  Message
		want string
	}{
		{text, `{"msgtype":"text","text":{"content":"你好"},"at":{"atMobiles":["138"],"atUserIds":["u1"],"isAtAll":true}}`},
		{link, `{"msgtype":"link","link":{"title":"title","text":"body","messageUrl":"url","picUrl":"pic"}}`},
		{markdown, `{"msgtype":"markdown","markdown":{"title":"title","text":"body"},"at":{"isAtAll":true}}`},
		{NewSingleActionCard("title", "body", "go", "url"), `{"msgtype":"actionCard","actionCard":{"title":"title","text":"body","singleTitle":"go","singleURL":"url","hideAvatar":"0","btnOrientation":"1"}}`},
		{multi, `{"msgtype":"actionCard","actionCard":{"title":"title","text":"body","btns":[{"title":"go","actionURL":"url"}],"hideAvatar":"0","btnOrientation":"0"}}`},
		{NewFeedCard([]FeedLink{{Title: "go", MessageURL: "url", PicURL: "pic"}}), `{"msgtype":"feedCard","feedCard":{"links":[{"title":"go","messageURL":"url","picURL":"pic"}]}}`},
		{NewText("hi"), `{"msgtype":"text","text":{"content":"hi"}}`},
	} {
		data, err := tc.msg.Payload()
		if err != nil {
			t.Fatal(err)
		}
		var got, want map[string]any
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(tc.want), &want); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%T payload = %s, want %s", tc.msg, data, tc.want)
		}
	}
}

func TestActionCardMentions(t *testing.T) {
	card := NewSingleActionCard("title", "body", "go", "url")
	card.At = At{UserIDs: []string{"u1"}, All: true}
	data, err := card.Payload()
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		At struct {
			UserIDs []string `json:"atUserIds"`
			All     bool     `json:"isAtAll"`
		} `json:"at"`
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.At.UserIDs) != 1 || !got.At.All {
		t.Fatalf("action card at = %+v, payload = %s", got.At, data)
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
		{"empty action card title", NewSingleActionCard("", "body", "go", "url")},
		{"empty action card text", NewSingleActionCard("title", "", "go", "url")},
		{"missing button URL", NewSingleActionCard("title", "body", "go", "")},
		{"missing buttons", NewMultiActionCard("title", "body", nil)},
		{"empty button", NewMultiActionCard("title", "body", []ActionCardButton{{}})},
		{"mixed buttons", &ActionCard{Title: "title", Text: "body", SingleTitle: "go", SingleURL: "url", Buttons: []ActionCardButton{{Title: "go", ActionURL: "url"}}}},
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

func TestInvalidEncoding(t *testing.T) {
	body, err := NewText("private-token\xff").Payload()
	_, typed := errors.AsType[*jsontext.SyntacticError](err)
	if body != nil || !errors.Is(err, ErrInvalidMessage) || !typed || strings.Contains(err.Error(), "private-token") {
		t.Fatalf("Payload() = %q, %v", body, err)
	}
}
