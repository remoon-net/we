package appupdate

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLatestVersion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"tag_name":"v0.7.0","prerelease":false}`))
	}))
	t.Cleanup(srv.Close)

	got, err := latestVersion(context.Background(), srv.Client(), srv.URL)
	if err != nil {
		t.Fatalf("latestVersion: %v", err)
	}
	if got != "0.7.0" {
		t.Fatalf("version = %q, want 0.7.0", got)
	}
}

func TestLatestVersionRejectsErrors(t *testing.T) {
	notFound := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(notFound.Close)
	if _, err := latestVersion(context.Background(), notFound.Client(), notFound.URL); err == nil {
		t.Fatal("expected error for non-200 status")
	}

	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"tag_name":""}`))
	}))
	t.Cleanup(empty.Close)
	if _, err := latestVersion(context.Background(), empty.Client(), empty.URL); err == nil {
		t.Fatal("expected error for empty tag_name")
	}
}

func TestNewer(t *testing.T) {
	for _, tc := range []struct {
		current, latest string
		want            bool
	}{
		{"0.6.2", "0.6.3", true},
		{"v0.6.2", "0.6.3", true},
		{"0.6.2", "0.6.2", false},
		{"0.6.2", "0.6.10", true},
		{"0.6.2", "0.7.0", true},
		{"0.0.0", "0.6.2", true},
		{"0.7.0", "0.6.9", false},
		{"0.6.2", "1.0.0-beta.1", true},
		{"dev", "0.6.2", false},
		{"0.6.2", "", false},
	} {
		if got := Newer(tc.current, tc.latest); got != tc.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", tc.current, tc.latest, got, tc.want)
		}
	}
}
