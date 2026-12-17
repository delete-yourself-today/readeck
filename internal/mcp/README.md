# Save articles through MCP

This fork serves stateless Streamable HTTP at `/mcp`. Its only tool,
`save_article`, accepts a public HTTP(S) URL and optional title and labels.
It returns the bookmark ID, link and `queued` status. Extraction happens later.
A repeated request can create a duplicate. Labels can trigger downstream jobs,
including audio generation for `tts`.

## Enable for one account

Leave `READECK_MCP` unset to disable these routes. To enable them, set it
to a JSON object like the following and restart Readeck. Use a root-mounted
HTTPS origin without a trailing slash.

```json
{
  "origin": "https://articles.example.org",
  "issuer": "https://auth.example.org",
  "jwks": "https://auth.example.org/jwks.json",
  "user_uid": "<Readeck user UID>",
  "subjects": {
    "readeck-chatgpt": "<Authelia subject for this client>",
    "readeck-claude": "<Authelia subject for this client>"
  }
}
```

Use the issuer and JWKS URI from Authelia discovery. Register each OAuth
client with its exact callback, two-factor sign-in, S256 PKCE, RS256 signed
access tokens, audience `https://articles.example.org/mcp` and scope
`readeck:save`. Bind each client ID to the intended user's exact access token
`sub`. Use the local user's stable UID from Readeck, distinct from the numeric
database ID and username. The account must have API bookmark write permission.
No Readeck API token is needed. Keep tokens out of configuration and logs.

Forward the Authorization header to Readeck. Allow public discovery at
`/.well-known/oauth-protected-resource` and its `/mcp` suffix. An anonymous
POST to `/mcp` should return 401 with a Bearer challenge pointing to that
metadata and requesting `readeck:save`. Browser login cookies do not grant access.

MCP checks the URL syntax and rejects obvious local destinations. Keep
Readeck's extractor denied IP ranges enabled. Any external extraction service
or proxy must enforce its own destination restrictions including redirects.

## Verify

After generating the normal Readeck test assets, run `go test ./internal/mcp`.
The integration test uses a temporary database and a local signing key server.
For a live check, reconnect each OAuth client, confirm the tool list, then save
a known public article and verify extraction in the intended account.
