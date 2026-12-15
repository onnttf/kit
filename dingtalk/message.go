package dingtalk

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
)

var ErrInvalidMessage = errors.New("dingtalk: invalid message")

type Message interface {
	Payload() ([]byte, error)
}

type At struct {
	Mobiles []string `json:"atMobiles,omitempty"`
	UserIDs []string `json:"atUserIds,omitempty"`
	All     bool     `json:"isAtAll,omitzero"`
}

type Text struct {
	Content string
	At      At
}

func NewText(content string) *Text {
	return &Text{Content: content}
}

func (m *Text) Payload() ([]byte, error) {
	if m == nil || m.Content == "" {
		return nil, fmt.Errorf("%w: text requires content", ErrInvalidMessage)
	}
	return payload("text", map[string]string{"content": m.Content}, m.At)
}

type Markdown struct {
	Title string
	Text  string
	At    At
}

func NewMarkdown(title, text string) *Markdown {
	return &Markdown{Title: title, Text: text}
}

func (m *Markdown) Payload() ([]byte, error) {
	if m == nil || m.Title == "" || m.Text == "" {
		return nil, fmt.Errorf("%w: markdown requires title and text", ErrInvalidMessage)
	}
	return payload("markdown", map[string]string{"title": m.Title, "text": m.Text}, m.At)
}

type Link struct {
	Title      string
	Text       string
	MessageURL string
	PicURL     string
}

func NewLink(title, text, messageURL string) *Link {
	return &Link{Title: title, Text: text, MessageURL: messageURL}
}

func (m *Link) Payload() ([]byte, error) {
	if m == nil || m.Title == "" || m.Text == "" || m.MessageURL == "" {
		return nil, fmt.Errorf("%w: link requires title, text and URL", ErrInvalidMessage)
	}
	return payload("link", map[string]string{
		"title":      m.Title,
		"text":       m.Text,
		"messageUrl": m.MessageURL,
		"picUrl":     m.PicURL,
	}, At{})
}

type ActionCardButton struct {
	Title     string `json:"title"`
	ActionURL string `json:"actionURL"`
}

type ActionCard struct {
	Title          string
	Text           string
	SingleTitle    string
	SingleURL      string
	Buttons        []ActionCardButton
	ButtonVertical bool
	At             At
}

func NewSingleActionCard(title, text, singleTitle, singleURL string) *ActionCard {
	return &ActionCard{Title: title, Text: text, SingleTitle: singleTitle, SingleURL: singleURL}
}

func NewMultiActionCard(title, text string, buttons []ActionCardButton) *ActionCard {
	return &ActionCard{Title: title, Text: text, Buttons: slices.Clone(buttons)}
}

func (m *ActionCard) Payload() ([]byte, error) {
	if m == nil || m.Title == "" || m.Text == "" {
		return nil, fmt.Errorf("%w: action card requires title and text", ErrInvalidMessage)
	}
	card := map[string]any{
		"title":          m.Title,
		"text":           m.Text,
		"hideAvatar":     "0",
		"btnOrientation": "1",
	}
	if m.ButtonVertical {
		card["btnOrientation"] = "0"
	}
	switch {
	case len(m.Buttons) == 0:
		if m.SingleTitle == "" || m.SingleURL == "" {
			return nil, fmt.Errorf("%w: action card requires a button", ErrInvalidMessage)
		}
		card["singleTitle"] = m.SingleTitle
		card["singleURL"] = m.SingleURL
	case m.SingleTitle != "" || m.SingleURL != "":
		return nil, fmt.Errorf("%w: conflicting action card buttons", ErrInvalidMessage)
	default:
		for i, button := range m.Buttons {
			if button.Title == "" || button.ActionURL == "" {
				return nil, fmt.Errorf("%w: button requires title and URL: index=%d", ErrInvalidMessage, i)
			}
		}
		card["btns"] = m.Buttons
	}
	return payload("actionCard", card, m.At)
}

type FeedLink struct {
	Title      string `json:"title"`
	MessageURL string `json:"messageURL"`
	PicURL     string `json:"picURL"`
}

type FeedCard struct {
	Links []FeedLink
}

func NewFeedCard(links []FeedLink) *FeedCard {
	return &FeedCard{Links: slices.Clone(links)}
}

func (m *FeedCard) Payload() ([]byte, error) {
	if m == nil || len(m.Links) == 0 {
		return nil, fmt.Errorf("%w: feed card requires links", ErrInvalidMessage)
	}
	return payload("feedCard", map[string][]FeedLink{"links": m.Links}, At{})
}

func payload(kind string, body any, at At) ([]byte, error) {
	msg := map[string]any{"msgtype": kind, kind: body}
	if !at.empty() {
		msg["at"] = at
	}
	data, err := json.Marshal(msg)
	if err != nil {
		return nil, fmt.Errorf("%w: encode message failed: type=%q: %w", ErrInvalidMessage, kind, err)
	}
	return data, nil
}

func (a At) empty() bool {
	return len(a.Mobiles) == 0 && len(a.UserIDs) == 0 && !a.All
}
