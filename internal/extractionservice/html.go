// SPDX-FileCopyrightText: © 2026 Readeck contributors
//
// SPDX-License-Identifier: AGPL-3.0-only

package extractionservice

import (
	"bytes"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

// Match srcset URLs without splitting commas inside data URLs. This follows
// the same pattern used by Readeck's extract package.
var srcsetURL = regexp.MustCompile(`(?i)(\S+)(\s+[\d.]+[xw])?(\s*(?:,|$))`)

func normalizeHTML(body string, target, endpoint *url.URL) ([]byte, error) {
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	base := target
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode || n.Data != "base" {
			continue
		}
		for _, a := range n.Attr {
			if a.Key == "href" {
				if u, err := url.Parse(resolveURL(a.Val, target, endpoint)); err == nil {
					base = u
				}
				break
			}
		}
		break
	}
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		for i, a := range n.Attr {
			if n.Data == "base" && a.Key == "href" {
				n.Attr[i].Val = base.String()
				continue
			}
			switch a.Key {
			case "href", "src", "poster", "data-src", "data-original", "data-lazy-src":
				n.Attr[i].Val = resolveURL(a.Val, base, endpoint)
			case "srcset", "data-srcset", "data-lazy-srcset":
				n.Attr[i].Val = srcsetURL.ReplaceAllStringFunc(a.Val, func(value string) string {
					parts := srcsetURL.FindStringSubmatch(value)
					return resolveURL(parts[1], base, endpoint) + parts[2] + parts[3]
				})
			}
		}
	}
	var buf bytes.Buffer
	if err := html.Render(&buf, doc); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func resolveURL(value string, base, endpoint *url.URL) string {
	value = strings.TrimSpace(value)
	if value == "" || strings.HasPrefix(value, "#") {
		return value
	}
	u, err := url.Parse(value)
	if err != nil {
		return value
	}
	// Both root-relative /https://publisher/... routes and absolute links
	// back to the service are used by Ladder-derived proxies.
	if u.Host == "" || strings.EqualFold(u.Host, endpoint.Host) {
		p := strings.TrimPrefix(u.EscapedPath(), "/")
		if strings.HasPrefix(p, "https://") || strings.HasPrefix(p, "http://") {
			if original, err := parseURL(p); err == nil {
				original.RawQuery = u.RawQuery
				original.Fragment = u.Fragment
				return original.String()
			}
		}
	}
	return base.ResolveReference(u).String()
}
