package installer

import (
	"context"
	"io"
	"net/http"
	"os"
	"testing"
	"time"
)

// This opt-in check contacts Apple and reads one byte from each image.
// It does not download the full images or start a VM.
func TestAppleRecoveryLiveMetadata(t *testing.T) {
	if os.Getenv("REIMS_GO_TEST_APPLE_RECOVERY") != "1" {
		t.Skip("set REIMS_GO_TEST_APPLE_RECOVERY=1 to contact Apple")
	}
	for _, release := range ListOnlineReleases() {
		t.Run(release.Slug, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
			defer cancel()
			client := newDirectRecoveryHTTPClient()
			asset, err := fetchRecoveryAsset(ctx, client, osRecoveryBaseURL, release.BoardID, recoveryOSTypeForBoard(release.Slug))
			if err != nil {
				t.Fatal(err)
			}
			data, err := fetchRecoveryChunklist(ctx, client, asset)
			if err != nil {
				t.Fatal(err)
			}
			chunks, err := parseSignedRecoveryChunklist(data)
			if err != nil || chunks.TotalSize <= 0 {
				t.Fatalf("invalid Apple chunklist: %v", err)
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.AssetURL, nil)
			if err != nil {
				t.Fatal(err)
			}
			for k, v := range recoveryHeaders(asset.AssetToken) {
				req.Header.Set(k, v)
			}
			req.Header.Set("Range", "bytes=0-0")
			resp, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusPartialContent {
				t.Fatalf("image range request: HTTP %d", resp.StatusCode)
			}
			if _, err := io.ReadFull(resp.Body, make([]byte, 1)); err != nil {
				t.Fatal(err)
			}
			t.Logf("Apple signed chunklist verified, image size %d bytes", chunks.TotalSize)
		})
	}
}
