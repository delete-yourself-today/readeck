// SPDX-License-Identifier: AGPL-3.0-only

package mcp_test

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/doug-martin/goqu/v9"
	jose "github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/stretchr/testify/require"

	"codeberg.org/readeck/readeck/internal/app"
	"codeberg.org/readeck/readeck/internal/bookmarks"
	"codeberg.org/readeck/readeck/internal/server"
	testapp "codeberg.org/readeck/readeck/internal/testing"
)

func TestMCP(t *testing.T) {
	t.Setenv("READECK_MCP", "")
	db := testapp.NewTestApp(t)
	defer db.Close(t)
	user := db.Users["user"].User
	const origin = "https://readeck.example.org"
	const meta = "/.well-known/oauth-protected-resource"
	const list = `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	const save = `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"save_article","arguments":{"url":"https://example.org/story#part","title":"Story","labels":["work","books","work"]}}}`
	srv := db.Srv
	request := func(path, token, body string) *httptest.ResponseRecorder {
		method := "POST"
		if body == "" {
			method = "GET"
		}
		req := httptest.NewRequest(method, origin+path, strings.NewReader(body))
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		return w
	}
	require.NotEqual(t, 200, request(meta, "", "").Code)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	keys := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "test", Use: "sig", Algorithm: "RS256"}}})
	}))
	defer keys.Close()
	old := http.DefaultTransport
	http.DefaultTransport = keys.Client().Transport
	defer func() { http.DefaultTransport = old }()
	t.Setenv("READECK_MCP", fmt.Sprintf(`{"origin":%q,"issuer":%q,"jwks":%q,"user_uid":%q,"subjects":{"client":"owner"}}`, origin, keys.URL, keys.URL, user.UID))
	srv = server.New()
	require.NoError(t, app.InitServer(srv))
	for _, path := range []string{meta, meta + "/mcp"} {
		w := request(path, "", "")
		require.Equal(t, 200, w.Code, w.Body.String())
		require.Contains(t, w.Body.String(), origin+"/mcp")
		require.Contains(t, w.Body.String(), "readeck:save")
	}
	w := request("/mcp", "", list)
	require.Equal(t, 401, w.Code, w.Body.String())
	require.Contains(t, w.Header().Get("WWW-Authenticate"), meta+"/mcp")
	require.Contains(t, w.Header().Get("WWW-Authenticate"), "readeck:save")
	sign := func(typ string, override map[string]any) string {
		signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, (&jose.SignerOptions{}).WithType(jose.ContentType(typ)).WithHeader("kid", "test"))
		require.NoError(t, err)
		claims := map[string]any{"iss": keys.URL, "sub": "owner", "aud": origin + "/mcp", "client_id": "client", "exp": time.Now().Add(time.Hour).Unix(), "scp": []string{"readeck:save"}}
		for k, v := range override {
			claims[k] = v
		}
		token, err := jwt.Signed(signer).Claims(claims).Serialize()
		require.NoError(t, err)
		return token
	}
	for k, v := range map[string]any{"sub": "other", "client_id": "unknown", "iss": "elsewhere", "aud": "notes", "exp": 1, "nbf": time.Now().Add(time.Hour).Unix()} {
		require.Equal(t, 401, request("/mcp", sign("at+jwt", map[string]any{k: v}), save).Code, k)
	}
	require.Equal(t, 401, request("/mcp", sign("JWT", nil), save).Code)
	require.Equal(t, 403, request("/mcp", sign("at+jwt", map[string]any{"scp": []string{"notes:append"}}), save).Code)
	token := sign("at+jwt", nil)
	require.Equal(t, 401, request("/mcp", token+"bad", save).Code)
	w = request("/mcp", token, `{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`)
	require.Equal(t, 200, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), "serverInfo")
	w = request("/mcp", sign("at+jwt", map[string]any{"scope": "openid readeck:save", "scp": nil}), list)
	require.Equal(t, 200, w.Code, w.Body.String())
	var catalog struct {
		Result struct{ Tools []struct{ Name string } }
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &catalog))
	require.Len(t, catalog.Result.Tools, 1, w.Body.String())
	require.Equal(t, "save_article", catalog.Result.Tools[0].Name)
	for _, bad := range []string{"file:///etc/hosts", "http://127.0.0.1", "http://[::1]", "https://router.home.arpa", "https://user:pass@example.org"} {
		w = request("/mcp", token, strings.Replace(save, "https://example.org/story#part", bad, 1))
		require.Contains(t, w.Body.String(), `"isError":true`)
	}
	require.Empty(t, testapp.Events().Records("task"))
	w = request("/mcp", token, save)
	require.Equal(t, 200, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), "queued")
	b, err := bookmarks.Bookmarks.GetOne(goqu.C("url").Eq("https://example.org/story"))
	require.NoError(t, err)
	require.Equal(t, user.ID, *b.UserID)
	require.Equal(t, "Story", b.Title)
	require.Equal(t, []string{"books", "work"}, []string(b.Labels))
	require.Contains(t, w.Body.String(), origin+"/bookmarks/"+b.UID)
	require.Len(t, testapp.Events().Records("task"), 1)

	const minimal = `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"save_article","arguments":{"url":"https://example.org/another"}}}`
	require.Contains(t, request("/mcp", token, minimal).Body.String(), "queued")
	require.NoError(t, user.Update(goqu.Record{"group": "none"}))
	require.Contains(t, request("/mcp", token, save).Body.String(), `"isError":true`)
	require.Len(t, testapp.Events().Records("task"), 2)
}
