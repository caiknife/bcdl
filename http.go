package bcdl

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const userAgent = "bcdl"

type HTTPDoer interface {
	Do(*http.Request) (*http.Response, error)
}

var defaultHTTPClient HTTPDoer = func() *http.Client {
	client, _ := newHTTPClient("")
	return client
}()

func newHTTPClient(proxy string) (*http.Client, error) {
	var transport *http.Transport
	if base, ok := http.DefaultTransport.(*http.Transport); ok {
		transport = base.Clone()
	} else {
		transport = &http.Transport{Proxy: http.ProxyFromEnvironment}
	}
	if transport.ResponseHeaderTimeout == 0 {
		transport.ResponseHeaderTimeout = 30 * time.Second
	}
	if proxy != "" {
		proxyURL, err := url.Parse(proxy)
		if err != nil || proxyURL.Hostname() == "" {
			return nil, fmt.Errorf("%w: %q", ErrInvalidProxy, proxy)
		}
		switch proxyURL.Scheme {
		case "http", "https", "socks5", "socks5h":
		default:
			return nil, fmt.Errorf("%w: %q", ErrInvalidProxy, proxy)
		}
		transport.Proxy = http.ProxyURL(proxyURL)
	}
	return &http.Client{Transport: transport}, nil
}

func validateHTTPURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("%w: %q", ErrInvalidHTTPURL, raw)
	}
	return u.String(), nil
}

func get(ctx context.Context, client HTTPDoer, rawURL string) (*http.Response, error) {
	validated, err := validateHTTPURL(rawURL)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, validated, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", validated, err)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		defer func() { _ = resp.Body.Close() }()
		return nil, fmt.Errorf("%w: GET %s: %s", ErrUnexpectedHTTPStatus, validated, resp.Status)
	}
	return resp, nil
}

func readLimited(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%w: limit %d bytes", ErrResponseTooLarge, limit)
	}
	return data, nil
}

func resolveHTTPURL(baseURL, ref string) (string, error) {
	base, err := url.Parse(baseURL)
	if err != nil {
		return "", fmt.Errorf("%w: base %q", ErrInvalidHTTPURL, baseURL)
	}
	refURL, err := url.Parse(strings.TrimSpace(ref))
	if err != nil {
		return "", fmt.Errorf("%w: %q", ErrInvalidHTTPURL, ref)
	}
	return validateHTTPURL(base.ResolveReference(refURL).String())
}
