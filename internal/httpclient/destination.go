// SPDX-FileCopyrightText: © 2026 Readeck contributors
//
// SPDX-License-Identifier: AGPL-3.0-only

package httpclient

import "net/http"

// CheckDestination applies Readeck's destination IP restrictions to a URL
// without fetching it. This also protects URLs delegated to external services.
func CheckDestination(uri string) error {
	req, err := http.NewRequest(http.MethodGet, uri, nil)
	if err != nil {
		return err
	}
	return (&Transport{}).checkDestIP(req)
}
