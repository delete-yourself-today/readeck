// SPDX-FileCopyrightText: © 2026 Readeck contributors
//
// SPDX-License-Identifier: AGPL-3.0-only

package extractionservice

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestFetch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/api/https://publisher.example/story%2Fpart", r.URL.EscapedPath())
		require.Equal(t, "tag=a&tag=b&next=%2Fother%3Fx%3D1", r.URL.RawQuery)
		require.Equal(t, "application/json", r.Header.Get("Accept"))
		require.Empty(t, r.Header.Get("Cookie"))
		require.Empty(t, r.Header.Get("Authorization"))
		_ = json.NewEncoder(w).Encode(map[string]string{"body": `<html><head><title>Article</title></head><body><article><p>Content</p><img src="/https://cdn.example/image%2Fone.jpg?width=800"><a href="/next">Next</a></article></body></html>`})
	}))
	defer server.Close()
	client := Client{Endpoint: server.URL + "/api/", HTTPClient: server.Client()}
	body, err := client.Fetch(context.Background(), "https://publisher.example/story%2Fpart?tag=a&tag=b&next=%2Fother%3Fx%3D1#section")
	require.NoError(t, err)
	require.Contains(t, string(body), `src="https://cdn.example/image%2Fone.jpg?width=800"`)
	require.Contains(t, string(body), `href="https://publisher.example/next"`)
	require.Contains(t, string(body), "<title>Article</title>")
}

func TestFetchFailures(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"HTTP error", 503, `unavailable`, "HTTP 503"},
		{"invalid JSON", 200, `<html>challenge</html>`, "decode extraction response"},
		{"missing body", 200, `{}`, "empty HTML"},
		{"empty body", 200, `{"body":"  "}`, "empty HTML"},
		{"wrong body type", 200, `{"body":42}`, "decode extraction response"},
		{"oversized response", 200, strings.Repeat("x", maxResponseSize+1), "exceeds"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			client := Client{Endpoint: server.URL + "/api", HTTPClient: server.Client()}
			_, err := client.Fetch(context.Background(), "https://publisher.example/article")
			require.ErrorContains(t, err, tc.want)
		})
	}
}

func TestFetchTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()
	client := Client{Endpoint: server.URL + "/api", HTTPClient: server.Client()}
	client.HTTPClient.Timeout = 30 * time.Millisecond
	_, err := client.Fetch(context.Background(), "https://publisher.example/article")
	require.ErrorContains(t, err, "request extraction service")
}

func TestNormalizeHTML(t *testing.T) {
	target, err := parseURL("https://publisher.example/news/article")
	require.NoError(t, err)
	endpoint, err := parseURL("https://wallhop.example/api/")
	require.NoError(t, err)
	body, err := normalizeHTML(`<html><head><base href="../assets/"></head><body>
<img src="photo.jpg" srcset="/https://cdn.example/a.jpg 1x, https://wallhop.example/https://cdn.example/b.jpg 2x">
<a href="https://wallhop.example/https://publisher.example/next?q=1#part">Next</a>
<a href="#part">Anchor</a><img src="data:image/png;base64,abc">
</body></html>`, target, endpoint)
	require.NoError(t, err)
	for _, want := range []string{
		`<base href="https://publisher.example/assets/"`,
		`src="https://publisher.example/assets/photo.jpg"`,
		`srcset="https://cdn.example/a.jpg 1x, https://cdn.example/b.jpg 2x"`,
		`href="https://publisher.example/next?q=1#part"`,
		`href="#part"`,
		`src="data:image/png;base64,abc"`,
	} {
		require.Contains(t, string(body), want)
	}
}
