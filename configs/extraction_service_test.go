// SPDX-FileCopyrightText: © 2026 Readeck contributors
//
// SPDX-License-Identifier: AGPL-3.0-only

package configs

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestExtractionServiceConfig(t *testing.T) {
	t.Run("environment", func(t *testing.T) {
		t.Setenv("READECK_EXTRACTOR_SERVICE_URL", "https://wallhop.io/api/")
		t.Setenv("READECK_EXTRACTOR_SERVICE_TIMEOUT", "45")
		var cf config
		require.NoError(t, cf.LoadEnv())
		require.Equal(t, "https://wallhop.io/api/", cf.Extractor.ServiceURL)
		require.Equal(t, 45, cf.Extractor.ServiceTimeout)
		require.NoError(t, cf.validate())
	})
	for _, endpoint := range []string{"/api/", "file:///tmp/article", "https://user:pass@example.com/api/", "https://example.com/api/?key=secret", "https://example.com/api/#fragment", "http://%invalid"} {
		t.Run(endpoint, func(t *testing.T) {
			var cf config
			cf.Extractor.ServiceURL = endpoint
			require.ErrorContains(t, cf.validate(), "extractor.service_url")
		})
	}
	t.Run("negative timeout", func(t *testing.T) {
		var cf config
		cf.Extractor.ServiceTimeout = -1
		require.ErrorContains(t, cf.validate(), "extractor.service_timeout")
	})
}
