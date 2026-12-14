package dingtalk

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const maxResponseBytes = 1 << 20

type Client struct {
	webhook    string
	secret     string
	httpClient *http.Client
}

type Option func(*Client)

func New(webhook string, opts ...Option) *Client {
	c := &Client{webhook: webhook, httpClient: &http.Client{Timeout: 30 * time.Second}}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

func WithSecret(secret string) Option {
	return func(c *Client) { c.secret = secret }
}

func WithHTTPClient(client *http.Client) Option {
	return func(c *Client) {
		if client != nil {
			c.httpClient = client
		}
	}
}

func WithTimeout(timeout time.Duration) Option {
	return func(c *Client) {
		if timeout > 0 {
			client := *c.httpClient
			client.Timeout = timeout
			c.httpClient = &client
		}
	}
}

func (c *Client) Send(ctx context.Context, msg Message) error {
	if c.webhook == "" {
		return errors.New("dingtalk: webhook is required")
	}
	if msg == nil {
		return ErrInvalidMessage
	}
	body, err := msg.Payload()
	if err != nil {
		return err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.webhook, bytes.NewReader(body))
	if err != nil {
		if u, ok := err.(*url.Error); ok {
			u.URL = ""
		}
		return fmt.Errorf("dingtalk: invalid webhook%.0w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if c.secret != "" {
		sign(req.URL, c.secret)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if u, ok := err.(*url.Error); ok {
			u.URL = ""
		}
		return fmt.Errorf("dingtalk: send request failed%.0w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("dingtalk: unexpected response: status=%d", resp.StatusCode)
	}
	return checkResponse(resp.Body)
}

func sign(u *url.URL, secret string) {
	timestamp := strconv.FormatInt(time.Now().UnixMilli(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "\n" + secret))
	q := u.Query()
	q.Set("timestamp", timestamp)
	q.Set("sign", base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	u.RawQuery = q.Encode()
}

type APIError struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
}

func (e *APIError) Error() string {
	return fmt.Sprintf("dingtalk: errcode=%d", e.ErrCode)
}

func checkResponse(body io.Reader) error {
	data, err := io.ReadAll(io.LimitReader(body, maxResponseBytes+1))
	if err != nil {
		return fmt.Errorf("dingtalk: read response failed%.0w", errors.Join(err))
	}
	if len(data) > maxResponseBytes {
		return fmt.Errorf("dingtalk: read response: limit_bytes=%d", maxResponseBytes)
	}
	var result struct {
		Code    *int   `json:"errcode"`
		Message string `json:"errmsg"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return fmt.Errorf("dingtalk: decode response failed%.0w", err)
	}
	if result.Code == nil {
		return errors.New("dingtalk: decode response: errcode is required")
	}
	if *result.Code != 0 {
		return &APIError{ErrCode: *result.Code, ErrMsg: result.Message}
	}
	return nil
}
