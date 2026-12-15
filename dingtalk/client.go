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
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const baseURL = "https://oapi.dingtalk.com"

type Client struct {
	accessToken string
	secret      string
	httpClient  *http.Client
}

type Option func(*Client)

func New(accessToken string, opts ...Option) (*Client, error) {
	accessToken = strings.TrimSpace(accessToken)
	if accessToken == "" {
		return nil, errors.New("dingtalk: access token is required")
	}
	c := &Client{accessToken: accessToken, httpClient: &http.Client{Timeout: 30 * time.Second}}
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

func (c *Client) Send(ctx context.Context, msg Message) error {
	if msg == nil {
		return ErrInvalidMessage
	}
	body, err := msg.Payload()
	if err != nil {
		return err
	}
	query := url.Values{"access_token": {c.accessToken}}
	endpoint := baseURL + "/robot/send?" + query.Encode()
	reader := bytes.NewReader(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, reader)
	if err != nil {
		return fmt.Errorf("dingtalk: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if c.secret != "" {
		sign(req.URL, c.secret)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("dingtalk: send request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("dingtalk: unexpected response: status=%d", resp.StatusCode)
	}

	var result struct {
		Code    *int   `json:"errcode"`
		Message string `json:"errmsg"`
	}
	if err := json.UnmarshalRead(resp.Body, &result); err != nil {
		return fmt.Errorf("dingtalk: decode response: %w", err)
	}
	if result.Code == nil {
		return errors.New("dingtalk: decode response: errcode is required")
	}
	if *result.Code != 0 {
		return &APIError{ErrCode: *result.Code, ErrMsg: result.Message}
	}
	return nil
}

type APIError struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
}

func (e *APIError) Error() string {
	return fmt.Sprintf("dingtalk: errcode=%d", e.ErrCode)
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
