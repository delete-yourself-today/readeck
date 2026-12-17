// SPDX-License-Identifier: AGPL-3.0-only

package mcp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	jose "github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

const scope = "readeck:save"
const metadata = "/.well-known/oauth-protected-resource"

type config struct {
	Origin   string            `json:"origin"`
	Issuer   string            `json:"issuer"`
	JWKS     string            `json:"jwks"`
	UserUID  string            `json:"user_uid"`
	Subjects map[string]string `json:"subjects"`
}

type claims struct {
	jwt.Claims
	ClientID string   `json:"client_id"`
	Scope    string   `json:"scope"`
	Scopes   []string `json:"scp"`
}

func (c config) authorize(keys oidc.KeySet, next http.Handler) http.Handler {
	challenge := fmt.Sprintf(`Bearer resource_metadata="%s%s/mcp", scope="%s"`, c.Origin, metadata, scope)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		token, ok := c.verify(r, keys)
		if !ok {
			w.Header().Set("WWW-Authenticate", challenge)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		scopes := token.Scopes
		if token.Scope != "" {
			scopes = strings.Fields(token.Scope)
		}
		if !slices.Contains(scopes, scope) {
			w.Header().Set("WWW-Authenticate", challenge+`, error="insufficient_scope"`)
			w.WriteHeader(http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		next.ServeHTTP(w, r)
	})
}

func (c config) verify(r *http.Request, keys oidc.KeySet) (claims, bool) {
	var t claims
	parts := strings.Fields(r.Header.Get("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || len(r.Header.Values("Authorization")) != 1 {
		return t, false
	}
	signed, err := jose.ParseSignedCompact(parts[1], []jose.SignatureAlgorithm{jose.RS256})
	if err != nil || signed.Signatures[0].Protected.ExtraHeaders["typ"] != "at+jwt" {
		return t, false
	}
	payload, err := keys.VerifySignature(r.Context(), parts[1])
	if err != nil || json.Unmarshal(payload, &t) != nil || t.Expiry == nil || t.Subject == "" || c.Subjects[t.ClientID] != t.Subject {
		return t, false
	}
	now := time.Now()
	expected := jwt.Expected{Issuer: c.Issuer, AnyAudience: jwt.Audience{c.Origin + "/mcp"}, Time: now}
	return t, now.Before(t.Expiry.Time()) && t.ValidateWithLeeway(expected, 0) == nil
}
