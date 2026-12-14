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

const (
	defaultTimeout   = 30 * time.Second
	maxResponseBytes = 1 << 20
)

type APIError struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
}

func (e *APIError) Error() string {
	return fmt.Sprintf("dingtalk: errcode=%d", e.ErrCode)
}

type HTTPError struct {
	StatusCode int
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("dingtalk: unexpected response: status=%d", e.StatusCode)
}

type operationError struct {
	op    string
	cause error
}

func (e *operationError) Error() string {
	return "dingtalk: " + e.op + " failed"
}

func (e *operationError) Unwrap() error {
	return e.cause
}

func webhookError(op string, err error) error {
	if u, ok := err.(*url.Error); ok {
		err = &url.Error{Op: u.Op, Err: u.Err}
	}
	return &operationError{op: op, cause: err}
}

type Client struct {
	webhook    string
	secret     string
	httpClient *http.Client
}

type Option func(*Client)

func New(webhook string, opts ...Option) *Client {
	c := &Client{webhook: webhook, httpClient: &http.Client{Timeout: defaultTimeout}}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

func WithSecret(secret string) Option {
	return func(c *Client) {
		c.secret = secret
	}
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
		if timeout <= 0 {
			return
		}
		client := *c.httpClient
		client.Timeout = timeout
		c.httpClient = &client
	}
}

func (c *Client) Send(ctx context.Context, msg Message) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if c.webhook == "" {
		return errors.New("dingtalk: webhook is required")
	}
	if msg == nil {
		return errors.New("dingtalk: message is required")
	}

	body, err := msg.Payload()
	if err != nil {
		return err
	}

	endpoint, err := c.endpoint()
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return webhookError("create request", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return webhookError("send request", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return &HTTPError{StatusCode: resp.StatusCode}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return webhookError("read response", err)
	}
	if len(data) > maxResponseBytes {
		return fmt.Errorf("dingtalk: read response: limit_bytes=%d", maxResponseBytes)
	}

	var result struct {
		ErrCode *int   `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return webhookError("decode response", err)
	}
	if result.ErrCode == nil {
		return errors.New("dingtalk: decode response: errcode is required")
	}
	if *result.ErrCode != 0 {
		return &APIError{ErrCode: *result.ErrCode, ErrMsg: result.ErrMsg}
	}
	return nil
}

func (c *Client) endpoint() (string, error) {
	if c.secret == "" {
		return c.webhook, nil
	}

	timestamp := strconv.FormatInt(time.Now().UnixMilli(), 10)
	sign, err := sign(timestamp, c.secret)
	if err != nil {
		return "", err
	}

	u, err := url.Parse(c.webhook)
	if err != nil {
		return "", webhookError("parse webhook", err)
	}
	q := u.Query()
	q.Set("timestamp", timestamp)
	q.Set("sign", sign)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func sign(timestamp, secret string) (string, error) {
	mac := hmac.New(sha256.New, []byte(secret))
	if _, err := mac.Write([]byte(timestamp + "\n" + secret)); err != nil {
		return "", fmt.Errorf("dingtalk: sign request: %w", err)
	}
	return base64.StdEncoding.EncodeToString(mac.Sum(nil)), nil
}
