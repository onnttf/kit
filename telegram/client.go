package telegram

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const baseURL = "https://api.telegram.org"

type Client struct {
	botToken   string
	httpClient *http.Client
}

type Option func(*Client)

func New(botToken string, opts ...Option) (*Client, error) {
	botToken = strings.TrimSpace(botToken)
	if botToken == "" {
		return nil, errors.New("telegram: bot token is required")
	}
	c := &Client{botToken: botToken, httpClient: &http.Client{Timeout: 30 * time.Second}}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	httpClient := *c.httpClient
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	c.httpClient = &httpClient
	return c, nil
}

func WithHTTPClient(client *http.Client) Option {
	return func(c *Client) {
		if client != nil {
			c.httpClient = client
		}
	}
}

func (c *Client) SendRichMessage(ctx context.Context, msg RichMessage) error {
	body, err := msg.payload()
	if err != nil {
		return err
	}
	endpoint := baseURL + "/bot" + url.PathEscape(c.botToken) + "/sendRichMessage"
	reader := bytes.NewReader(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, reader)
	if err != nil {
		return fmt.Errorf("telegram: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("telegram: send request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	var result struct {
		OK          *bool  `json:"ok"`
		ErrorCode   *int   `json:"error_code"`
		Description string `json:"description"`
	}
	if err := json.UnmarshalRead(resp.Body, &result); err != nil {
		return fmt.Errorf("telegram: decode response: status=%d: %w", resp.StatusCode, err)
	}
	if resp.StatusCode == http.StatusOK && result.OK != nil && *result.OK {
		return nil
	}
	if result.ErrorCode != nil {
		return fmt.Errorf("telegram: unexpected response: status=%d error_code=%d description=%q", resp.StatusCode, *result.ErrorCode, result.Description)
	}
	if result.Description != "" {
		return fmt.Errorf("telegram: unexpected response: status=%d description=%q", resp.StatusCode, result.Description)
	}
	if result.OK == nil {
		return fmt.Errorf("telegram: decode response: status=%d: ok is required", resp.StatusCode)
	}
	return fmt.Errorf("telegram: unexpected response: status=%d ok=%t", resp.StatusCode, *result.OK)
}
