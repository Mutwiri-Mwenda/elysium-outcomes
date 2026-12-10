package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	DefaultTimeout         = 10 * time.Second
	DefaultMaxResponseSize = int64(8 * 1024 * 1024)
)

type Config struct {
	BaseURL         string
	Timeout         time.Duration
	MaxResponseSize int64
}

type Client struct {
	baseURL         string
	httpClient      *http.Client
	maxResponseSize int64
}

type Response struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

func NewClient(cfg Config) (*Client, error) {
	baseURL := strings.TrimSpace(cfg.BaseURL)

	if baseURL == "" {
		return nil, fmt.Errorf("base URL is required")
	}

	parsed, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("invalid base URL: %w", err)
	}

	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("unsupported URL scheme")
	}

	if parsed.Hostname() == "" {
		return nil, fmt.Errorf("base URL must contain a host")
	}

	if parsed.User != nil {
		return nil, fmt.Errorf("base URL must not contain credentials")
	}

	if parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" {
		return nil, fmt.Errorf("base URL must not contain query or fragment")
	}

	if parsed.Path != "" && parsed.Path != "/" {
		return nil, fmt.Errorf("base URL must not contain a path")
	}

	if cfg.Timeout < 0 {
		return nil, fmt.Errorf("timeout must not be negative")
	}

	if cfg.Timeout == 0 {
		cfg.Timeout = DefaultTimeout
	}

	if cfg.MaxResponseSize < 0 {
		return nil, fmt.Errorf("maximum response size must not be negative")
	}

	if cfg.MaxResponseSize == 0 {
		cfg.MaxResponseSize = DefaultMaxResponseSize
	}

	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{
			Timeout: cfg.Timeout,
			CheckRedirect: func(
				req *http.Request,
				via []*http.Request,
			) error {
				return http.ErrUseLastResponse
			},
		},
		maxResponseSize: cfg.MaxResponseSize,
	}, nil
}

func (c *Client) PostInfo(
	ctx context.Context,
	payload any,
) (*Response, error) {
	if ctx == nil {
		return nil, &TransportError{
			Kind:  ErrorKindRequest,
			Stage: "validate context",
			Cause: fmt.Errorf("context must not be nil"),
		}
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, &TransportError{
			Kind:  ErrorKindRequest,
			Stage: "encode request",
			Cause: err,
		}
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		c.baseURL+"/info",
		bytes.NewReader(body),
	)
	if err != nil {
		return nil, &TransportError{
			Kind:  ErrorKindRequest,
			Stage: "create request",
			Cause: err,
		}
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, &TransportError{
			Kind:  ErrorKindNetwork,
			Stage: "execute request",
			Cause: err,
		}
	}
	defer resp.Body.Close()

	limited := &io.LimitedReader{
		R: resp.Body,
		N: c.maxResponseSize,
	}

	responseBody, err := io.ReadAll(limited)
	if err != nil {
		return nil, &TransportError{
			Kind:  ErrorKindResponse,
			Stage: "read response",
			Cause: err,
		}
	}

	if limited.N == 0 {
		var extra [1]byte

		n, err := io.ReadFull(resp.Body, extra[:])

		if n > 0 {
			return nil, &ResponseTooLargeError{
				Limit: c.maxResponseSize,
			}
		}

		if err != io.EOF {
			return nil, &TransportError{
				Kind:  ErrorKindResponse,
				Stage: "read response boundary",
				Cause: err,
			}
		}
	}

	return &Response{
		StatusCode: resp.StatusCode,
		Header:     resp.Header.Clone(),
		Body:       responseBody,
	}, nil
}
