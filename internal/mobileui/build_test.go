package mobileui

import (
	"slices"
	"testing"

	"remoon.net/we/internal/store"
)

func TestBuildEntries(t *testing.T) {
	services := []store.Service{
		{Name: "@", Title: "主页代理", Upstream: "127.0.0.1:8080", Enabled: true},
		{Name: "blog", Title: "博客", Upstream: "127.0.0.1:8081", Enabled: true},
		{Name: "note", Upstream: "127.0.0.1:8082", Enabled: true},
		{Name: "off", Title: "停用", Upstream: "127.0.0.1:8083", Enabled: false},
	}

	const adminURL = "http://we-net.localhost:7799/#token=abc"
	entries := BuildEntries(services, 7799, adminURL)
	var got []string
	for _, e := range entries {
		got = append(got, string(e.Kind)+"|"+e.Key+"|"+e.Title+"|"+e.Subtitle+"|"+e.URL)
	}
	want := []string{
		"admin|admin|管理页|we-net.localhost|http://we-net.localhost:7799/#token=abc",
		"home|home|我的主页|we.localhost|http://we.localhost:7799",
		"service|service:blog|博客|blog.we-net.localhost|http://blog.we-net.localhost:7799",
		"service|service:note|note|note.we-net.localhost|http://note.we-net.localhost:7799",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("entries =\n%q\nwant\n%q", got, want)
	}

	custom := BuildEntries(nil, 18080, "")
	if custom[0].URL != "http://we-net.localhost:18080" || custom[1].URL != "http://we.localhost:18080" {
		t.Errorf("custom port URLs = %q, %q", custom[0].URL, custom[1].URL)
	}
	fallback := BuildEntries(nil, 0, "")
	if fallback[0].URL != "http://we-net.localhost:7799" {
		t.Errorf("invalid port should fall back to default, got %q", fallback[0].URL)
	}
}
