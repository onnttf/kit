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
	All     bool     `json:"isAtAll,omitempty"`
}

type Text struct {
	Content string
	At      At
}

func NewText(content string) *Text {
	return &Text{Content: content}
}

func (m *Text) Payload() ([]byte, error) {
	if m == nil {
		return nil, fmt.Errorf("%w: nil message", ErrInvalidMessage)
	}
	if m.Content == "" {
		return nil, fmt.Errorf("%w: empty content", ErrInvalidMessage)
	}
	return json.Marshal(struct {
		MsgType string `json:"msgtype"`
		Text    struct {
			Content string `json:"content"`
		} `json:"text"`
		At At `json:"at,omitempty"`
	}{
		MsgType: "text",
		Text: struct {
			Content string `json:"content"`
		}{Content: m.Content},
		At: m.At,
	})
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
	if m == nil {
		return nil, fmt.Errorf("%w: nil message", ErrInvalidMessage)
	}
	if m.Title == "" || m.Text == "" {
		return nil, fmt.Errorf("%w: empty title or text", ErrInvalidMessage)
	}
	return json.Marshal(struct {
		MsgType  string `json:"msgtype"`
		Markdown struct {
			Title string `json:"title"`
			Text  string `json:"text"`
		} `json:"markdown"`
		At At `json:"at,omitempty"`
	}{
		MsgType: "markdown",
		Markdown: struct {
			Title string `json:"title"`
			Text  string `json:"text"`
		}{Title: m.Title, Text: m.Text},
		At: m.At,
	})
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
	if m == nil {
		return nil, fmt.Errorf("%w: nil message", ErrInvalidMessage)
	}
	if m.Title == "" || m.Text == "" || m.MessageURL == "" {
		return nil, fmt.Errorf("%w: empty title, text or url", ErrInvalidMessage)
	}
	type linkPayload struct {
		Title      string `json:"title"`
		Text       string `json:"text"`
		MessageURL string `json:"messageUrl"`
		PicURL     string `json:"picUrl"`
	}
	return json.Marshal(struct {
		MsgType string      `json:"msgtype"`
		Link    linkPayload `json:"link"`
	}{MsgType: "link", Link: linkPayload(*m)})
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
}

func NewSingleActionCard(title, text, singleTitle, singleURL string) *ActionCard {
	return &ActionCard{Title: title, Text: text, SingleTitle: singleTitle, SingleURL: singleURL}
}

func NewMultiActionCard(title, text string, buttons []ActionCardButton) *ActionCard {
	return &ActionCard{Title: title, Text: text, Buttons: slices.Clone(buttons)}
}

func (m *ActionCard) Payload() ([]byte, error) {
	if m == nil {
		return nil, fmt.Errorf("%w: nil message", ErrInvalidMessage)
	}
	if m.Title == "" || m.Text == "" {
		return nil, fmt.Errorf("%w: empty title or text", ErrInvalidMessage)
	}
	hideAvatar := "0"
	btnOrientation := "1"
	if m.ButtonVertical {
		btnOrientation = "0"
	}
	card := struct {
		Title             string             `json:"title"`
		Text              string             `json:"text"`
		SingleTitle       string             `json:"singleTitle,omitempty"`
		SingleURL         string             `json:"singleURL,omitempty"`
		Buttons           []ActionCardButton `json:"btns,omitempty"`
		HideAvatar        string             `json:"hideAvatar"`
		ButtonOrientation string             `json:"btnOrientation"`
	}{
		Title:             m.Title,
		Text:              m.Text,
		SingleTitle:       m.SingleTitle,
		SingleURL:         m.SingleURL,
		Buttons:           m.Buttons,
		HideAvatar:        hideAvatar,
		ButtonOrientation: btnOrientation,
	}
	return json.Marshal(struct {
		MsgType    string `json:"msgtype"`
		ActionCard any    `json:"actionCard"`
	}{MsgType: "actionCard", ActionCard: card})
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
	if m == nil {
		return nil, fmt.Errorf("%w: nil message", ErrInvalidMessage)
	}
	if len(m.Links) == 0 {
		return nil, fmt.Errorf("%w: no links", ErrInvalidMessage)
	}
	return json.Marshal(struct {
		MsgType  string `json:"msgtype"`
		FeedCard struct {
			Links []FeedLink `json:"links"`
		} `json:"feedCard"`
	}{
		MsgType: "feedCard",
		FeedCard: struct {
			Links []FeedLink `json:"links"`
		}{Links: m.Links},
	})
}
