package telegram

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"
)

var ErrInvalidMessage = errors.New("telegram: invalid message")

type RichMessage struct {
	ChatID   string
	HTML     string
	Markdown string
}

func (msg RichMessage) payload() ([]byte, error) {
	chatID := strings.TrimSpace(msg.ChatID)
	if chatID == "" {
		return nil, fmt.Errorf("%w: chat ID is required", ErrInvalidMessage)
	}
	hasHTML := strings.TrimSpace(msg.HTML) != ""
	hasMarkdown := strings.TrimSpace(msg.Markdown) != ""
	if hasHTML == hasMarkdown {
		return nil, fmt.Errorf("%w: exactly one of HTML and Markdown is required", ErrInvalidMessage)
	}
	payload := struct {
		ChatID      string `json:"chat_id"`
		RichMessage struct {
			HTML     string `json:"html,omitempty"`
			Markdown string `json:"markdown,omitempty"`
		} `json:"rich_message"`
	}{ChatID: chatID}
	if hasHTML {
		payload.RichMessage.HTML = msg.HTML
	} else {
		payload.RichMessage.Markdown = msg.Markdown
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("%w: encode rich message: %w", ErrInvalidMessage, err)
	}
	return body, nil
}
