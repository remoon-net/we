// Package appupdate checks the newest release for platforms that cannot
// install updates themselves, such as Android.
package appupdate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	// LatestReleaseURL is the GitHub Releases API endpoint of the newest release.
	LatestReleaseURL = "https://api.github.com/repos/remoon-net/we/releases/latest"
	// DownloadURL is the download page the app sends users to.
	DownloadURL = "https://we.remoon.net/download/"
)

// LatestVersion returns the newest released version without the leading "v".
func LatestVersion(ctx context.Context, client *http.Client) (string, error) {
	return latestVersion(ctx, client, LatestReleaseURL)
}

func latestVersion(ctx context.Context, client *http.Client, url string) (string, error) {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "we-local")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub Releases 返回 %d", resp.StatusCode)
	}
	var payload struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&payload); err != nil {
		return "", err
	}
	version := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(payload.TagName), "v"))
	if version == "" {
		return "", errors.New("GitHub Releases 缺少 tag_name")
	}
	return version, nil
}

// Newer reports whether latest is a newer version than current. Only numeric
// versions such as 0.6.3 are compared; anything else reports false.
func Newer(current, latest string) bool {
	cur, ok := parseVersion(current)
	if !ok {
		return false
	}
	lat, ok := parseVersion(latest)
	if !ok {
		return false
	}
	for i := range cur {
		if lat[i] != cur[i] {
			return lat[i] > cur[i]
		}
	}
	return false
}

func parseVersion(raw string) ([3]int, bool) {
	v := strings.TrimPrefix(strings.TrimSpace(raw), "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) == 0 || len(parts) > 3 {
		return [3]int{}, false
	}
	var out [3]int
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return [3]int{}, false
		}
		out[i] = n
	}
	return out, true
}
