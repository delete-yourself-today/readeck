// SPDX-FileCopyrightText: © 2026 Readeck contributors
//
// SPDX-License-Identifier: AGPL-3.0-only

package tasks

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"codeberg.org/readeck/readeck/configs"
	"codeberg.org/readeck/readeck/internal/httpclient"
	"codeberg.org/readeck/readeck/pkg/extract"
)

func TestExternalHTML(t *testing.T) {
	// These tests modify global configuration and must run sequentially.
	original := configs.Config
	t.Cleanup(func() {
		configs.Config = original
		configs.InitConfiguration()
	})
	configs.Config.Extractor.DeniedIPs = nil
	configs.InitConfiguration()
	publisher := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<article>Direct article</article>"))
	}))
	defer publisher.Close()

	for _, tc := range []struct {
		name     string
		enabled  bool
		status   int
		supplied bool
		want     string
	}{
		{"disabled retains supplied HTML", false, 200, true, "Supplied article"},
		{"enabled retains supplied HTML", true, 200, true, "Supplied article"},
		{"unavailable service is skipped for supplied HTML", true, 503, true, "Supplied article"},
		{"enabled handles URL-only save", true, 200, false, "External article"},
		{"failure falls back to direct fetch", true, 503, false, "Direct article"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls++
				w.WriteHeader(tc.status)
				_ = json.NewEncoder(w).Encode(map[string]string{"body": "<article>External article</article>"})
			}))
			defer server.Close()
			configs.Config.Extractor.ServiceURL = ""
			if tc.enabled {
				configs.Config.Extractor.ServiceURL = server.URL + "/api/"
			}
			ex, err := extract.New(publisher.URL+"/article", extract.WithClient(NewClient()))
			require.NoError(t, err)
			defer ex.Client().CloseIdleConnections()
			if tc.supplied {
				httpclient.AddToCache(ex.Client(), ex.URL.String(), http.Header{"Content-Type": {"text/html"}}, []byte("<article>Supplied article</article>"))
			}
			success := loadExternalHTML(ex)
			require.Equal(t, tc.enabled && !tc.supplied && tc.status == 200, success)
			if tc.enabled && !tc.supplied {
				require.Equal(t, 1, calls)
			} else {
				require.Zero(t, calls)
			}
			rsp, err := extract.Fetch(extract.WithRequestType(context.Background(), extract.PageRequest), ex.Client(), ex.URL.String())
			require.NoError(t, err)
			defer rsp.Body.Close() //nolint:errcheck
			body, err := io.ReadAll(rsp.Body)
			require.NoError(t, err)
			require.Contains(t, string(body), tc.want)
		})
	}

	t.Run("blocked source is not sent to service", func(t *testing.T) {
		configs.Config.Extractor.DeniedIPs = original.Extractor.DeniedIPs
		configs.InitConfiguration()
		configs.Config.Extractor.ServiceURL = "http://127.0.0.1:1/api/"
		ex, err := extract.New("http://127.0.0.1/private", extract.WithClient(NewClient()))
		require.NoError(t, err)
		require.ErrorContains(t, httpclient.CheckDestination(ex.URL.String()), "blocked by rule")
		require.False(t, loadExternalHTML(ex))
		require.False(t, httpclient.IsInCache(ex.Client(), ex.URL.String()))
	})
}
