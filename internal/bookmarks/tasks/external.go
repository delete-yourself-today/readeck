// SPDX-FileCopyrightText: © 2026 Readeck contributors
//
// SPDX-License-Identifier: AGPL-3.0-only

package tasks

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"codeberg.org/readeck/readeck/configs"
	"codeberg.org/readeck/readeck/internal/extractionservice"
	"codeberg.org/readeck/readeck/internal/httpclient"
	"codeberg.org/readeck/readeck/pkg/extract"
)

// loadExternalHTML runs in the extraction worker when no main page was supplied.
// Failures leave the pipeline to fetch the page directly.
func loadExternalHTML(ex *extract.Extractor) bool {
	endpoint := configs.Config.Extractor.ServiceURL
	if endpoint == "" || httpclient.IsInCache(ex.Client(), ex.URL.String()) {
		return false
	}

	// Apply the same destination restrictions as a direct page fetch before
	// sending the original URL to a remote service.
	if err := httpclient.CheckDestination(ex.URL.String()); err != nil {
		ex.Log().Warn("external extraction skipped", slog.Any("err", err))
		return false
	}

	timeout := time.Duration(configs.Config.Extractor.ServiceTimeout) * time.Second
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	client := httpclient.New()
	client.Timeout = timeout
	defer client.CloseIdleConnections()
	service := extractionservice.Client{Endpoint: endpoint, HTTPClient: client}

	ex.Log().Info("requesting external extraction")
	body, err := service.Fetch(context.Background(), ex.URL.String())
	if err != nil {
		ex.Log().Warn("external extraction failed; using original input", slog.Any("err", err))
		return false
	}

	httpclient.AddToCache(ex.Client(), ex.URL.String(), http.Header{
		"Content-Type": {"text/html; charset=utf-8"},
	}, body)
	ex.Log().Info("external extraction received", slog.Int("bytes", len(body)))
	return true
}
