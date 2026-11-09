// SPDX-FileCopyrightText: © 2026 Readeck contributors
//
// SPDX-License-Identifier: AGPL-3.0-only

// Package extractionservice adapts an external HTML service to Readeck's
// existing extraction pipeline. WallHop's JSON API is the initial backend.
package extractionservice

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const maxResponseSize = 20 << 20

// Client fetches source HTML. Endpoint is the API prefix, for example
// https://wallhop.io/api/. No user cookies or authorization are forwarded.
type Client struct {
	Endpoint   string
	HTTPClient *http.Client
}

// Fetch returns UTF-8 HTML with links resolved against the original URL,
// rather than against the service's proxy routes.
func (c Client) Fetch(ctx context.Context, source string) ([]byte, error) {
	target, err := parseURL(source)
	if err != nil {
		return nil, fmt.Errorf("invalid article URL: %w", err)
	}
	target.Fragment = ""
	endpoint, err := parseURL(c.Endpoint)
	if err != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" {
		return nil, fmt.Errorf("invalid extraction service endpoint %q", c.Endpoint)
	}

	// WallHop accepts the target URL after /api/, with its query string
	// remaining the request query. Do not clean paths or re-encode the target.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		strings.TrimRight(endpoint.String(), "/")+"/"+target.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	client := c.HTTPClient
	if client == nil {
		return nil, fmt.Errorf("extraction service HTTP client is required")
	}
	rsp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request extraction service: %w", err)
	}
	defer rsp.Body.Close() //nolint:errcheck
	if rsp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("extraction service returned HTTP %d", rsp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(rsp.Body, maxResponseSize+1))
	if err != nil {
		return nil, fmt.Errorf("read extraction response: %w", err)
	}
	if len(data) > maxResponseSize {
		return nil, fmt.Errorf("extraction response exceeds %d bytes", maxResponseSize)
	}
	var result struct {
		Body string `json:"body"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("decode extraction response: %w", err)
	}
	if strings.TrimSpace(result.Body) == "" {
		return nil, fmt.Errorf("extraction service returned empty HTML")
	}
	return normalizeHTML(result.Body, target, endpoint)
}

func parseURL(value string) (*url.URL, error) {
	u, err := url.Parse(value)
	if err != nil {
		return nil, err
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return nil, fmt.Errorf("expected an HTTP(S) URL without credentials")
	}
	return u, nil
}
