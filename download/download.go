package download

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

const (
	defaultMaxBytes = 100 << 20
	defaultTimeout  = 30 * time.Second
)

var (
	ErrInvalidURL       = errors.New("download: invalid url")
	ErrInvalidPath      = errors.New("download: invalid path")
	ErrUnexpectedStatus = errors.New("download: unexpected response")
	ErrTooLarge         = errors.New("download: response too large")
	ErrExists           = errors.New("download: file exists")
)

type Client struct {
	httpClient *http.Client
	maxBytes   int64
	headers    http.Header
	overwrite  bool
}

type Option func(*Client)

func New(opts ...Option) *Client {
	c := &Client{
		httpClient: &http.Client{Timeout: defaultTimeout},
		maxBytes:   defaultMaxBytes,
		headers:    make(http.Header),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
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

func WithMaxBytes(n int64) Option {
	return func(c *Client) {
		if n > 0 {
			c.maxBytes = n
		}
	}
}

func WithHeader(key, value string) Option {
	return func(c *Client) {
		if key != "" {
			c.headers.Set(key, value)
		}
	}
}

func WithOverwrite(v bool) Option {
	return func(c *Client) {
		c.overwrite = v
	}
}

func Bytes(ctx context.Context, rawURL string, opts ...Option) ([]byte, error) {
	return New(opts...).Bytes(ctx, rawURL)
}

func File(ctx context.Context, rawURL, path string, opts ...Option) error {
	return New(opts...).File(ctx, rawURL, path)
}

func (c *Client) Bytes(ctx context.Context, rawURL string) ([]byte, error) {
	resp, err := c.open(ctx, rawURL)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	var buf bytes.Buffer
	if err := copyLimited(&buf, resp.Body, c.maxBytes); err != nil {
		return nil, fmt.Errorf("download: read response: %w", err)
	}
	return buf.Bytes(), nil
}

func (c *Client) File(ctx context.Context, rawURL, path string) (err error) {
	if path == "" {
		return fmt.Errorf("%w: path=%q", ErrInvalidPath, path)
	}
	if !c.overwrite {
		if _, err := os.Stat(path); err == nil {
			return fmt.Errorf("%w: path=%q", ErrExists, path)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("download: stat destination: path=%q: %w", path, err)
		}
	}

	resp, err := c.open(ctx, rawURL)
	if err != nil {
		return err
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("download: create directory: path=%q: %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".*.tmp")
	if err != nil {
		return fmt.Errorf("download: create temp file: path=%q: %w", path, err)
	}
	tmpPath := tmp.Name()
	defer func() {
		removeErr := os.Remove(tmpPath)
		if err == nil && removeErr != nil && !errors.Is(removeErr, fs.ErrNotExist) {
			err = fmt.Errorf("download: remove temp file: path=%q: %w", tmpPath, removeErr)
		}
	}()

	if err := copyLimited(tmp, resp.Body, c.maxBytes); err != nil {
		closeErr := tmp.Close()
		if closeErr != nil {
			return errors.Join(
				fmt.Errorf("download: write temp file: path=%q: %w", path, err),
				fmt.Errorf("download: close temp file: path=%q: %w", path, closeErr),
			)
		}
		return fmt.Errorf("download: write temp file: path=%q: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("download: close temp file: path=%q: %w", path, err)
	}

	if c.overwrite {
		if info, statErr := os.Stat(path); statErr == nil && info.IsDir() {
			return fmt.Errorf("download: replace destination: path=%q: %w", path, os.ErrInvalid)
		} else if statErr != nil && !errors.Is(statErr, fs.ErrNotExist) {
			return fmt.Errorf("download: stat destination: path=%q: %w", path, statErr)
		}
		if err := os.Rename(tmpPath, path); err != nil {
			return fmt.Errorf("download: replace destination: path=%q: %w", path, err)
		}
		return nil
	}

	if err := os.Link(tmpPath, path); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("%w: path=%q", ErrExists, path)
		}
		return fmt.Errorf("download: link temp file: path=%q: %w", path, err)
	}
	return nil
}

func (c *Client) open(ctx context.Context, rawURL string) (*http.Response, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := validateURL(rawURL); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("download: create request: %w", err)
	}
	for key, values := range c.headers {
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download: send request: %w", err)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		_, _ = io.CopyN(io.Discard, resp.Body, min(c.maxBytes, 4<<10))
		_ = resp.Body.Close()
		return nil, fmt.Errorf("%w: status=%d", ErrUnexpectedStatus, resp.StatusCode)
	}
	return resp, nil
}

func validateURL(rawURL string) error {
	u, err := url.ParseRequestURI(rawURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return fmt.Errorf("%w: url=%q", ErrInvalidURL, rawURL)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("%w: scheme=%q", ErrInvalidURL, u.Scheme)
	}
	return nil
}

func copyLimited(dst io.Writer, src io.Reader, maxBytes int64) error {
	limited := &io.LimitedReader{R: src, N: maxBytes}
	if _, err := io.Copy(dst, limited); err != nil {
		return err
	}
	if limited.N != 0 {
		return nil
	}
	var extra [1]byte
	if _, err := io.ReadFull(src, extra[:]); err == nil {
		return fmt.Errorf("%w: limit_bytes=%d", ErrTooLarge, maxBytes)
	} else if !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}
