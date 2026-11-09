// SPDX-FileCopyrightText: © 2026 Readeck contributors
//
// SPDX-License-Identifier: AGPL-3.0-only

package httpclient

import (
	"fmt"
	"net"
	"net/http"

	"golang.org/x/net/idna"

	"codeberg.org/readeck/readeck/configs"
)

// CheckDestination applies Readeck's destination IP restrictions to a URL
// without fetching it. This also protects URLs delegated to external services.
func CheckDestination(uri string) error {
	req, err := http.NewRequest(http.MethodGet, uri, nil)
	if err != nil {
		return err
	}
	if len(configs.ExtractorDeniedIPs()) == 0 {
		return nil
	}

	hostname := req.URL.Hostname()
	host, err := idna.ToASCII(hostname)
	if err != nil {
		return fmt.Errorf("invalid hostname %s: %w", hostname, err)
	}
	ips, err := net.LookupIP(host)
	if err != nil {
		return fmt.Errorf("cannot resolve %s: %w", host, err)
	}
	for _, ip := range ips {
		if err := checkDestinationIP(ip); err != nil {
			return err
		}
	}
	return nil
}

func checkDestinationIP(ip net.IP) error {
	for _, cidr := range configs.ExtractorDeniedIPs() {
		if cidr.Contains(ip) {
			return fmt.Errorf("ip %s is blocked by rule %s", ip, cidr)
		}
	}
	return nil
}
