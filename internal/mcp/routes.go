// SPDX-License-Identifier: AGPL-3.0-only

package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/go-chi/chi/v5"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"codeberg.org/readeck/readeck/internal/bookmarks/routes"
	"codeberg.org/readeck/readeck/internal/server"
)

// SetupRoutes registers the optional save-only endpoint and its OAuth metadata.
func SetupRoutes(s *server.Server) error {
	raw := os.Getenv("READECK_MCP")
	if raw == "" {
		return nil
	}
	var c config
	if json.Unmarshal([]byte(raw), &c) != nil || !c.valid() {
		return errors.New("invalid READECK_MCP configuration")
	}
	ctx := oidc.ClientContext(context.Background(), &http.Client{Timeout: 10 * time.Second})
	c.mount(s, oidc.NewRemoteKeySet(ctx, c.JWKS))
	return nil
}

func (c config) valid() bool {
	for _, v := range []string{c.Origin, c.Issuer, c.JWKS} {
		u, err := url.Parse(v)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
			u.ForceQuery || u.RawQuery != "" || u.Fragment != "" || (v == c.Origin && u.Path != "") {
			return false
		}
	}
	for id, sub := range c.Subjects {
		if id == "" || sub == "" {
			return false
		}
	}
	return len(c.Subjects) > 0 && c.UserUID != ""
}

func (c config) mount(s *server.Server, keys oidc.KeySet) {
	discovery := chi.NewRouter()
	discovery.Get("/", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"resource":                 c.Origin + "/mcp",
			"authorization_servers":    []string{c.Issuer},
			"scopes_supported":         []string{scope},
			"bearer_methods_supported": []string{"header"},
		})
	})
	s.AddRoute(metadata, discovery)
	s.AddRoute(metadata+"/mcp", discovery)

	srv := mcp.NewServer(&mcp.Implementation{Name: "readeck", Version: "1.0.0"}, nil)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "save_article",
		Description: "Save a public article URL to Readeck. Extraction runs asynchronously. The tts label requests audio generation.",
		Meta:        mcp.Meta{"securitySchemes": []any{map[string]any{"type": "oauth2", "scopes": []string{scope}}}},
	}, c.save)
	handler := mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return srv },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true},
	)
	s.AddRoute("/mcp", c.authorize(keys, handler))
}

type article struct {
	URL    string   `json:"url" jsonschema:"Public HTTP or HTTPS article URL"`
	Title  string   `json:"title,omitempty"`
	Labels []string `json:"labels,omitempty"`
}

type result struct {
	ID     string `json:"id"`
	Link   string `json:"link"`
	Status string `json:"status"`
}

func (c config) save(ctx context.Context, _ *mcp.CallToolRequest, a article) (*mcp.CallToolResult, result, error) {
	if !publicURL(a.URL) {
		return nil, result{}, errors.New("provide a public HTTP or HTTPS URL")
	}
	id, err := routes.SaveMCPBookmark(ctx, c.UserUID, a.URL, a.Title, a.Labels)
	if err != nil {
		return nil, result{}, err
	}
	return nil, result{ID: id, Link: c.Origin + "/bookmarks/" + id, Status: "queued"}, nil
}

// Reject obvious local targets before queueing. Readeck's extractor enforces
// its denied IP ranges at dial time, including after redirects.
func publicURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	h := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if ip, err := netip.ParseAddr(h); err == nil {
		ip = ip.Unmap()
		return ip.IsGlobalUnicast() && !ip.IsPrivate() && ip.Zone() == "" && !netip.MustParsePrefix("100.64.0.0/10").Contains(ip)
	}
	return strings.Contains(h, ".") && !strings.HasSuffix(h, ".localhost") && !strings.HasSuffix(h, ".local") && !strings.HasSuffix(h, ".home.arpa")
}
