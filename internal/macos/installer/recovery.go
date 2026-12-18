package installer

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Nwflower/reims-go/internal/downloader"
)

const (
	osRecoveryBaseURL   = "https://osrecovery.apple.com"
	osRecoveryUserAgent = "InternetRecovery/1.0"
)

// OnlineRelease describes a supported macOS Recovery image from Apple.
type OnlineRelease struct {
	Name    string `json:"name"`
	Slug    string `json:"slug"`
	BoardID string `json:"board_id"`
	Major   int    `json:"major"`
}

// Board IDs are from OpenCorePkg's macrecovery boards.json.
var builtinOnlineReleases = []OnlineRelease{
	{Name: "macOS Tahoe 26", Slug: "tahoe", BoardID: "Mac-CFF7D910A743CAAF", Major: 26},
	{Name: "macOS Sequoia 15", Slug: "sequoia", BoardID: "Mac-7BA5B2D9E42DDD94", Major: 15},
	{Name: "macOS Sonoma 14", Slug: "sonoma", BoardID: "Mac-827FAC58A8FDFA22", Major: 14},
	{Name: "macOS Ventura 13", Slug: "ventura", BoardID: "Mac-B4831CEBD52A0C4C", Major: 13},
	{Name: "macOS Monterey 12", Slug: "monterey", BoardID: "Mac-E43C1C25D4880AD6", Major: 12},
	{Name: "macOS Big Sur 11", Slug: "big-sur", BoardID: "Mac-2BD1B31983FE1663", Major: 11},
}

// ListOnlineReleases returns the supported major Recovery releases.
func ListOnlineReleases() []OnlineRelease {
	return append([]OnlineRelease(nil), builtinOnlineReleases...)
}

func onlineReleaseMajor(r OnlineRelease) int {
	if r.Major != 0 {
		return r.Major
	}
	fields := strings.Fields(r.Name)
	if len(fields) == 0 {
		return 0
	}
	major, _ := strconv.Atoi(fields[len(fields)-1])
	return major
}

type recoveryAsset struct {
	AssetURL     string
	AssetToken   string
	ChunklistURL string
	ChunkToken   string
}

func resolveOnlineRelease(list []OnlineRelease, query string) (OnlineRelease, bool) {
	if len(list) == 0 {
		return OnlineRelease{}, false
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" || q == "latest" {
		return list[0], true
	}
	// Strip optional "macos " prefix or point version (e.g. "13.7.8" -> "13").
	qNoPrefix := strings.TrimPrefix(q, "macos ")
	major := qNoPrefix
	if dot := strings.IndexByte(major, '.'); dot > 0 && !strings.HasPrefix(major, "10.") {
		major = major[:dot]
	}
	for _, r := range list {
		m := onlineReleaseMajor(r)
		if m != 11 && m != 12 && m != 13 && m != 14 && m != 15 && m != 26 {
			continue
		}
		slug := strings.ToLower(r.Slug)
		name := strings.ToLower(r.Name)
		fields := strings.Fields(name)
		verTok := ""
		if len(fields) > 0 {
			verTok = fields[len(fields)-1]
		}
		if q == slug || qNoPrefix == slug || strings.ReplaceAll(qNoPrefix, " ", "-") == slug ||
			q == verTok || major == verTok || strings.Contains(name, qNoPrefix) {
			return r, true
		}
	}
	return OnlineRelease{}, false
}

func onlineImageFilename(r OnlineRelease) string {
	// "macOS Tahoe 26" -> "macOS-Tahoe-26-online-installer.dmg"
	// "macOS Big Sur 11" -> "macOS-Big-Sur-11-online-installer.dmg"
	parts := strings.Fields(strings.TrimSpace(r.Name))
	if len(parts) >= 3 && strings.EqualFold(parts[0], "macOS") {
		parts = parts[1 : len(parts)-1]
	} else if len(parts) >= 2 && strings.EqualFold(parts[0], "macOS") {
		parts = parts[1:]
	}
	name := strings.Join(parts, "-")
	if name == "" {
		name = strings.ToUpper(r.Slug[:1]) + r.Slug[1:]
	}
	return fmt.Sprintf("macOS-%s-%d-online-installer.dmg", name, onlineReleaseMajor(r))
}

func randUpperHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return strings.ToUpper(hex.EncodeToString(b))
}

func newDirectRecoveryHTTPClient() *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil // Direct connection to osrecovery.apple.com / oscdn.apple.com.
	return &http.Client{Transport: tr, Timeout: 25 * time.Second, CheckRedirect: downloader.CheckSameOriginRedirect}
}

func appleRecoveryAssetURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Port() != "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	// Apple Internet Recovery still issues HTTP URLs on this CDN. Recovery
	// bytes are authenticated separately by Apple's signed chunklist.
	if host == "oscdn.apple.com" {
		return u.Scheme == "http" || u.Scheme == "https"
	}
	return u.Scheme == "https" && strings.HasSuffix(host, ".cdn-apple.com")
}

// fetchRecoveryAsset performs Apple's 2-step osrecovery handshake to obtain
// the BaseSystem.dmg download URL, BaseSystem.chunklist URL, and AssetTokens,
// retrying transient EOF / connection reset errors.
func fetchRecoveryAsset(ctx context.Context, client *http.Client, baseURL, boardID, osType string) (*recoveryAsset, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		asset, err := fetchRecoveryAssetOnce(ctx, client, baseURL, boardID, osType)
		if err == nil {
			return asset, nil
		}
		lastErr = err
		select {
		case <-time.After(time.Duration(250*(attempt+1)) * time.Millisecond):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return nil, lastErr
}

func fetchRecoveryAssetOnce(ctx context.Context, client *http.Client, baseURL, boardID, osType string) (*recoveryAsset, error) {
	if baseURL == "" {
		baseURL = osRecoveryBaseURL
	}
	baseURL = strings.TrimRight(baseURL, "/")
	if client == nil {
		client = newDirectRecoveryHTTPClient()
	}
	if osType == "" {
		osType = "default"
	}

	// Step 1: GET / to acquire a session cookie.
	req1, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/", nil)
	if err != nil {
		return nil, err
	}
	req1.Header.Set("User-Agent", osRecoveryUserAgent)
	req1.Header.Set("Connection", "close")
	resp1, err := client.Do(req1)
	if err != nil {
		return nil, fmt.Errorf("osrecovery session: %w", err)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp1.Body, 64<<10))
	resp1.Body.Close()
	if resp1.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("osrecovery session: HTTP %d", resp1.StatusCode)
	}
	var sessionCookie string
	for _, ck := range resp1.Cookies() {
		if ck.Name == "session" && ck.Value != "" {
			sessionCookie = ck.Name + "=" + ck.Value
			break
		}
	}
	if sessionCookie == "" {
		return nil, errors.New("osrecovery response missing session cookie")
	}

	// Step 2: POST /InstallationPayload/RecoveryImage with board-id.
	body := fmt.Sprintf("cid=%s\nsn=%s\nbid=%s\nk=%s\nfg=%s\nos=%s\n",
		randUpperHex(8),
		"00000000000000000",
		boardID,
		randUpperHex(32),
		randUpperHex(32),
		osType,
	)
	req2, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/InstallationPayload/RecoveryImage", strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req2.Header.Set("User-Agent", osRecoveryUserAgent)
	req2.Header.Set("Content-Type", "text/plain")
	req2.Header.Set("Cookie", sessionCookie)
	req2.Header.Set("Connection", "close")
	resp2, err := client.Do(req2)
	if err != nil {
		return nil, fmt.Errorf("osrecovery image query: %w", err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("osrecovery image query: HTTP %d", resp2.StatusCode)
	}

	kv := map[string]string{}
	sc := bufio.NewScanner(io.LimitReader(resp2.Body, 256<<10))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			continue
		}
		kv[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	if kv["AU"] == "" {
		return nil, errors.New("osrecovery response missing asset URL (AU)")
	}
	if baseURL == osRecoveryBaseURL && (!appleRecoveryAssetURL(kv["AU"]) || !appleRecoveryAssetURL(kv["CU"])) {
		return nil, errors.New("osrecovery returned an untrusted recovery asset or chunklist URL")
	}
	return &recoveryAsset{
		AssetURL:     kv["AU"],
		AssetToken:   kv["AT"],
		ChunklistURL: kv["CU"],
		ChunkToken:   kv["CT"],
	}, nil
}

func fetchRecoveryChunklist(ctx context.Context, client *http.Client, asset *recoveryAsset) ([]byte, error) {
	if asset == nil || asset.ChunklistURL == "" {
		return nil, errors.New("missing recovery chunklist URL")
	}
	if client == nil {
		client = newDirectRecoveryHTTPClient()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.ChunklistURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", osRecoveryUserAgent)
	if asset.ChunkToken != "" {
		req.Header.Set("Cookie", "AssetToken="+asset.ChunkToken)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("recovery chunklist HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 16<<20))
}

func recoveryHeaders(token string) map[string]string {
	h := map[string]string{
		"User-Agent": osRecoveryUserAgent,
	}
	if token != "" {
		h["Cookie"] = "AssetToken=" + token
	}
	return h
}

func recoveryOSTypeForBoard(slug string) string {
	// Matches reims-util: only macOS Tahoe 26 uses os=latest; all earlier
	// macOS releases use os=default for their pinned board ID.
	if strings.EqualFold(strings.TrimSpace(slug), "tahoe") {
		return "latest"
	}
	return "default"
}

// fetchMatchingRecoveryAsset queries osrecovery.apple.com for boardID and
// verifies that the returned BaseSystem.chunklist matches expectedChunklist
// byte-for-byte, falling back between default and latest osType if needed.
func fetchMatchingRecoveryAsset(ctx context.Context, client *http.Client, baseURL, boardID, slug string, expectedChunklist []byte) (*recoveryAsset, string, error) {
	primary := recoveryOSTypeForBoard(slug)
	alt := "latest"
	if primary == "latest" {
		alt = "default"
	}
	var lastErr error
	for _, osType := range []string{primary, alt} {
		asset, err := fetchRecoveryAsset(ctx, client, baseURL, boardID, osType)
		if err != nil {
			lastErr = err
			continue
		}
		if len(expectedChunklist) == 0 {
			return asset, osType, nil
		}
		cuBytes, cuErr := fetchRecoveryChunklist(ctx, client, asset)
		if cuErr != nil {
			lastErr = cuErr
			continue
		}
		if bytes.Equal(cuBytes, expectedChunklist) {
			return asset, osType, nil
		}
		lastErr = fmt.Errorf("os=%s chunklist mismatch with partition BaseSystem.chunklist", osType)
	}
	if lastErr == nil {
		lastErr = errors.New("no matching recovery asset found")
	}
	return nil, "", lastErr
}

func (c *Client) downloadOnlineDirect(ctx context.Context, rel OnlineRelease, onUpdate func(Update)) (*Result, error) {
	finalPath := filepath.Join(c.InstallersDir, onlineImageFilename(rel))
	client := newDirectRecoveryHTTPClient()
	osType := recoveryOSTypeForBoard(rel.Slug)
	asset, err := fetchRecoveryAsset(ctx, client, osRecoveryBaseURL, rel.BoardID, osType)
	// Apple may return a different major release for the alternate OS type.
	// A failed request must not silently download an image under the wrong name.
	if err != nil {
		return nil, err
	}
	chunkBytes, err := fetchRecoveryChunklist(ctx, client, asset)
	if err != nil {
		return nil, err
	}
	chunklist, err := parseSignedRecoveryChunklist(chunkBytes)
	if err != nil {
		return nil, err
	}
	if st, statErr := os.Stat(finalPath); statErr == nil && st.Size() == chunklist.TotalSize {
		if err = verifyRecoveryImage(ctx, finalPath, chunklist); err == nil {
			return &Result{Image: finalPath, Version: strconv.Itoa(rel.Major)}, nil
		}
		_ = os.Remove(finalPath)
	}
	partPath := finalPath + ".part"
	step := fmt.Sprintf("downloading %s Recovery DMG", rel.Name)
	onUpdate(Update{Kind: KindStep, Step: step, Message: step, Percent: -1})
	request := downloader.Request{URL: asset.AssetURL, DestPath: partPath, ExpectedSize: chunklist.TotalSize, IntegrityBytes: chunkBytes, Headers: recoveryHeaders(asset.AssetToken), Resume: true, DirectHint: true, SameOriginRedirects: true,
		RefreshHeaders: func(rctx context.Context) (map[string]string, error) {
			fresh, ferr := fetchRecoveryAsset(rctx, client, osRecoveryBaseURL, rel.BoardID, osType)
			if ferr != nil {
				return nil, ferr
			}
			return recoveryHeaders(fresh.AssetToken), nil
		},
	}
	progress := func(p downloader.Progress) {
		onUpdate(Update{Kind: KindProgress, Step: step, Done: p.Done, Total: p.Total, Percent: percentOf(p.Done, p.Total)})
	}
	var dlErr error
	var provider downloader.Provider
	if c.Downloader != nil {
		provider = c.Downloader()
	}
	if provider != nil {
		dlErr = provider.Download(ctx, request, progress)
	}
	if dlErr != nil && ctx.Err() == nil {
		onUpdate(Update{Kind: KindNote, Message: "Accelerated download failed; retrying with the built-in downloader: " + dlErr.Error(), Percent: -1})
	}
	if dlErr != nil || provider == nil {
		builtIn := downloader.NewParallelDownloader(func() downloader.ParallelOptions {
			return downloader.ParallelOptions{Connections: 4, ProxyMode: downloader.ProxyModeSystem, StallTimeout: 30 * time.Second, MaxRetries: 5}
		})
		dlErr = builtIn.Download(ctx, request, progress)
	}
	if dlErr != nil {
		return nil, dlErr
	}
	if err := verifyRecoveryImage(ctx, partPath, chunklist); err != nil {
		return nil, err
	}
	if err := os.Rename(partPath, finalPath); err != nil {
		return nil, err
	}
	return &Result{Image: finalPath, Version: strconv.Itoa(rel.Major)}, nil
}
