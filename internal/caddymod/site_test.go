package caddymod

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/caddyserver/caddy/v2/caddyconfig"
)

func loadBaseCaddyfile(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("../../Caddyfile")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func adaptCaddyfile(t *testing.T, content []byte) string {
	t.Helper()
	adapter := caddyconfig.GetAdapter("caddyfile")
	if adapter == nil {
		t.Fatal("caddyfile adapter not registered")
	}
	cfg, _, err := adapter.Adapt(content, nil)
	if err != nil {
		t.Fatalf("adapt generated Caddyfile: %v\n%s", err, content)
	}
	return string(cfg)
}

func TestBuildCaddyfileWithServices(t *testing.T) {
	base := loadBaseCaddyfile(t)
	content, err := BuildCaddyfile(base, []ServiceRoute{
		{Name: "blog", Upstream: "127.0.0.1:8080"},
		{Name: "docs", Upstream: "unix//tmp/well-docs.sock"},
		{Name: "@", Upstream: "http://127.0.0.1:9000"},
	}, 7799)
	if err != nil {
		t.Fatalf("BuildCaddyfile: %v", err)
	}
	text := string(content)
	if !strings.Contains(text, "handle /.well-known/we-local.json") {
		t.Errorf("generated Caddyfile missing well-known route:\n%s", text)
	}
	if strings.Index(text, "welocal_home") > strings.Index(text, "reverse_proxy http://127.0.0.1:9000") {
		t.Errorf("welocal_home must be routed before homepage reverse_proxy:\n%s", text)
	}
	if !strings.Contains(text, "http://blog.me.localhost:7799") || !strings.Contains(text, "http://docs.me.localhost:7799") {
		t.Errorf("generated Caddyfile missing service blocks:\n%s", text)
	}
	if got := strings.Count(text, "request_header @welocal_forwarded_host Host {http.request.header.X-Forwarded-Host}"); got != 3 {
		t.Errorf("generated Caddyfile forwarded-host preamble count = %d, want 3:\n%s", got, text)
	}

	custom, err := BuildCaddyfile(base, []ServiceRoute{
		{Name: "blog", Upstream: "127.0.0.1:8080"},
		{Name: "@", Upstream: "http://127.0.0.1:9000"},
	}, 18080)
	if err != nil {
		t.Fatalf("BuildCaddyfile custom port: %v", err)
	}
	customText := string(custom)
	if strings.Contains(customText, ":7799") {
		t.Errorf("custom port Caddyfile still contains default port:\n%s", customText)
	}
	for _, want := range []string{
		"http://we.localhost:18080",
		"http://me.localhost:18080",
		"http://*.me.localhost:18080",
		"http://*.we.localhost:18080",
		"http://*.*.we.localhost:18080",
		"http://blog.me.localhost:18080",
	} {
		if !strings.Contains(customText, want) {
			t.Errorf("custom port Caddyfile missing %q:\n%s", want, customText)
		}
	}
	if _, err := BuildCaddyfile(base, nil, 0); err == nil {
		t.Error("expected error for invalid port")
	}

	adapted := adaptCaddyfile(t, content)
	for _, want := range []string{
		"blog.me.localhost",
		"127.0.0.1:8080",
		"docs.me.localhost",
		"unix//tmp/well-docs.sock",
		"127.0.0.1:9000",
		"/.well-known/we-local.json",
		"X-Forwarded-Host",
	} {
		if !strings.Contains(adapted, want) {
			t.Errorf("adapted config missing %q", want)
		}
	}
}

func TestBuildCaddyfilePresetEmptyHomeService(t *testing.T) {
	base := loadBaseCaddyfile(t)
	content, err := BuildCaddyfile(base, []ServiceRoute{
		{Name: "@"},
		{Name: "blog", Upstream: "127.0.0.1:8080"},
	}, 7799)
	if err != nil {
		t.Fatalf("BuildCaddyfile: %v", err)
	}
	text := string(content)
	if !strings.Contains(text, "\troute {\n\t\twelocal_home\n\t}") {
		t.Errorf("empty @ service should keep built-in homepage route:\n%s", text)
	}
	if strings.Contains(text, "handle /.well-known/we-local.json") {
		t.Errorf("empty @ service should not replace homepage route:\n%s", text)
	}
	if !strings.Contains(text, "http://blog.me.localhost:7799") {
		t.Errorf("generated Caddyfile missing blog route:\n%s", text)
	}
	adapted := adaptCaddyfile(t, content)
	if !strings.Contains(adapted, "welocal_home") || !strings.Contains(adapted, "blog.me.localhost") {
		t.Errorf("adapted config missing expected handlers")
	}
}

func TestBuildCaddyfileWithoutHomeService(t *testing.T) {
	base := loadBaseCaddyfile(t)
	content, err := BuildCaddyfile(base, []ServiceRoute{
		{Name: "blog", Upstream: "127.0.0.1:8080"},
	}, 7799)
	if err != nil {
		t.Fatalf("BuildCaddyfile: %v", err)
	}
	text := string(content)
	if strings.Contains(text, "handle /.well-known/we-local.json") || strings.Contains(text, "127.0.0.1:9000") {
		t.Errorf("generated Caddyfile should keep default homepage:\n%s", text)
	}
	adapted := adaptCaddyfile(t, content)
	if !strings.Contains(adapted, "welocal_home") || !strings.Contains(adapted, "blog.me.localhost") {
		t.Errorf("adapted config missing expected handlers")
	}
}

func TestServiceRouterReload(t *testing.T) {
	base := loadBaseCaddyfile(t)
	routes := []ServiceRoute{{Name: "blog", Upstream: "127.0.0.1:8080"}}
	var providerErr error
	var loadErr error
	var loaded []string
	router := newServiceRouter(base, func() ([]ServiceRoute, error) {
		return routes, providerErr
	}, 7799, func(content []byte) error {
		if loadErr != nil {
			return loadErr
		}
		loaded = append(loaded, string(content))
		return nil
	})

	if err := router.Reload(); err != nil {
		t.Fatalf("initial Reload: %v", err)
	}
	if len(loaded) != 1 || !strings.Contains(loaded[0], "http://blog.me.localhost:7799") {
		t.Fatalf("loaded = %v", loaded)
	}

	routes = append(routes, ServiceRoute{Name: "docs", Upstream: "127.0.0.1:8081"})
	if err := router.Reload(); err != nil {
		t.Fatalf("second Reload: %v", err)
	}
	if len(loaded) != 2 || !strings.Contains(loaded[1], "http://docs.me.localhost:7799") {
		t.Fatalf("loaded = %v", loaded)
	}

	providerErr = errors.New("store down")
	if err := router.Reload(); err == nil {
		t.Fatal("Reload should fail when provider fails")
	}
	if len(loaded) != 2 {
		t.Fatalf("loader called after provider failure: %d", len(loaded))
	}

	providerErr = nil
	routes = append(routes, ServiceRoute{Name: "api", Upstream: "127.0.0.1:8082"})
	loadErr = errors.New("caddy rejected config")
	if err := router.Reload(); err == nil {
		t.Fatal("Reload should fail when loader fails")
	}
	if len(loaded) != 2 {
		t.Fatalf("loaded changed after loader failure: %d", len(loaded))
	}

	loadErr = nil
	if err := router.SetPort(18080); err != nil {
		t.Fatalf("SetPort: %v", err)
	}
	if err := router.Reload(); err != nil {
		t.Fatalf("Reload after SetPort: %v", err)
	}
	if len(loaded) != 3 || !strings.Contains(loaded[2], "http://blog.me.localhost:18080") || router.Port() != 18080 {
		t.Fatalf("loaded after SetPort = %v", loaded)
	}
}

func TestServiceRouterSkipsUnchangedReload(t *testing.T) {
	base := loadBaseCaddyfile(t)
	routes := []ServiceRoute{{Name: "blog", Upstream: "127.0.0.1:8080"}}
	var loaded []string
	var loadErr error
	router := newServiceRouter(base, func() ([]ServiceRoute, error) {
		return append([]ServiceRoute(nil), routes...), nil
	}, 7799, func(content []byte) error {
		if loadErr != nil {
			return loadErr
		}
		loaded = append(loaded, string(content))
		return nil
	})

	if err := router.Reload(); err != nil {
		t.Fatalf("initial Reload: %v", err)
	}
	if err := router.Reload(); err != nil {
		t.Fatalf("unchanged Reload: %v", err)
	}
	if len(loaded) != 1 {
		t.Fatalf("unchanged config reloaded %d times, want 1", len(loaded))
	}

	routes = append(routes, ServiceRoute{Name: "docs", Upstream: "127.0.0.1:8081"})
	if err := router.Reload(); err != nil {
		t.Fatalf("Reload after service change: %v", err)
	}
	if len(loaded) != 2 {
		t.Fatalf("loaded = %d, want 2", len(loaded))
	}
	if err := router.Reload(); err != nil {
		t.Fatalf("unchanged Reload after change: %v", err)
	}
	if len(loaded) != 2 {
		t.Fatalf("loaded = %d, want 2", len(loaded))
	}

	routes = append(routes, ServiceRoute{Name: "api", Upstream: "127.0.0.1:8082"})
	loadErr = errors.New("caddy rejected config")
	if err := router.Reload(); err == nil {
		t.Fatal("Reload should fail when loader fails")
	}
	loadErr = nil
	if err := router.Reload(); err != nil {
		t.Fatalf("Reload retry after failure: %v", err)
	}
	if len(loaded) != 3 {
		t.Fatalf("loaded = %d, want 3", len(loaded))
	}

	router.Invalidate()
	if err := router.Reload(); err != nil {
		t.Fatalf("Reload after Invalidate: %v", err)
	}
	if len(loaded) != 4 {
		t.Fatalf("loaded = %d, want 4 after Invalidate", len(loaded))
	}
}

func TestBuildCaddyfileLocalListenToggle(t *testing.T) {
	base := loadBaseCaddyfile(t)
	off, err := BuildCaddyfile(base, nil, 7799)
	if err != nil {
		t.Fatalf("BuildCaddyfile: %v", err)
	}
	offText := string(off)
	if strings.Contains(offText, "http://:7799") || strings.Contains(offText, "welocal_whip") {
		t.Fatalf("local listen block should be disabled by default:\n%s", offText)
	}
	if err := ValidateCaddyfile(off); err != nil {
		t.Fatalf("ValidateCaddyfile off: %v", err)
	}

	on, err := BuildCaddyfileWithOptions(base, nil, 7799, CaddyfileOptions{LocalListen: true})
	if err != nil {
		t.Fatalf("BuildCaddyfileWithOptions: %v", err)
	}
	onText := string(on)
	if !strings.Contains(onText, "http://:7799") || !strings.Contains(onText, "welocal_whip") {
		t.Fatalf("local listen block should be enabled:\n%s", onText)
	}
	if err := ValidateCaddyfile(on); err != nil {
		t.Fatalf("ValidateCaddyfile on: %v", err)
	}

	custom, err := BuildCaddyfileWithOptions(base, nil, 18080, CaddyfileOptions{LocalListen: true})
	if err != nil {
		t.Fatalf("BuildCaddyfileWithOptions custom port: %v", err)
	}
	if !strings.Contains(string(custom), "http://:18080") || strings.Contains(string(custom), ":7799") {
		t.Fatalf("local listen block missing custom port:\n%s", custom)
	}
}

func TestServiceRouterLocalListenReload(t *testing.T) {
	base := loadBaseCaddyfile(t)
	var loaded []string
	router := newServiceRouter(base, func() ([]ServiceRoute, error) {
		return nil, nil
	}, 7799, func(content []byte) error {
		loaded = append(loaded, string(content))
		return nil
	})

	if err := router.Reload(); err != nil {
		t.Fatalf("initial Reload: %v", err)
	}
	if strings.Contains(loaded[0], "welocal_whip") {
		t.Fatalf("local listen should be off by default: %s", loaded[0])
	}

	router.SetLocalListen(true)
	if err := router.Reload(); err != nil {
		t.Fatalf("Reload after enable: %v", err)
	}
	if !strings.Contains(loaded[1], "welocal_whip") {
		t.Fatalf("local listen should be enabled: %s", loaded[1])
	}

	router.SetLocalListen(false)
	if err := router.Reload(); err != nil {
		t.Fatalf("Reload after disable: %v", err)
	}
	if strings.Contains(loaded[2], "welocal_whip") {
		t.Fatalf("local listen should be disabled again: %s", loaded[2])
	}
}

func TestBuildCaddyfileRejectsInvalidService(t *testing.T) {
	base := loadBaseCaddyfile(t)
	if _, err := BuildCaddyfile(base, []ServiceRoute{{Name: "", Upstream: "127.0.0.1:8080"}}, 7799); err == nil {
		t.Fatal("expected error for empty service name")
	}
	if _, err := BuildCaddyfile(base, []ServiceRoute{{Name: "blog", Upstream: "127.0.0.1:8080\ninjected"}}, 7799); err == nil {
		t.Fatal("expected error for newline in upstream")
	}
}

func TestBuildCaddyfileCustomDeclarations(t *testing.T) {
	base := loadBaseCaddyfile(t)
	content, err := BuildCaddyfile(base, []ServiceRoute{
		{
			Name: "blog",
			Caddyfile: `handle /api/* {
	reverse_proxy 127.0.0.1:8080
}
handle {
	file_server /srv/blog
}`,
		},
		{
			Name:      "@",
			Caddyfile: "reverse_proxy 127.0.0.1:9000",
		},
	}, 7799)
	if err != nil {
		t.Fatalf("BuildCaddyfile: %v", err)
	}
	text := string(content)
	for _, want := range []string{
		"http://blog.me.localhost:7799 {",
		"\thandle /api/* {",
		"\t\treverse_proxy 127.0.0.1:8080",
		"\t\tfile_server /srv/blog",
		"handle /.well-known/we-local.json",
		"\treverse_proxy 127.0.0.1:9000",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("generated Caddyfile missing %q:\n%s", want, text)
		}
	}
	if got := strings.Count(text, "request_header @welocal_forwarded_host Host {http.request.header.X-Forwarded-Host}"); got != 2 {
		t.Errorf("custom Caddyfile forwarded-host preamble count = %d, want 2:\n%s", got, text)
	}
	if strings.Contains(text, "route {\n\t\treverse_proxy 127.0.0.1:8080") {
		t.Errorf("custom caddyfile should replace default reverse_proxy route:\n%s", text)
	}
	adapted := adaptCaddyfile(t, content)
	for _, want := range []string{
		"blog.me.localhost",
		"file_server",
		"127.0.0.1:9000",
		"/.well-known/we-local.json",
	} {
		if !strings.Contains(adapted, want) {
			t.Errorf("adapted config missing %q", want)
		}
	}
}

func TestBuildCaddyfileCustomOnlyService(t *testing.T) {
	base := loadBaseCaddyfile(t)
	content, err := BuildCaddyfile(base, []ServiceRoute{
		{Name: "static", Caddyfile: "file_server /srv/static"},
	}, 7799)
	if err != nil {
		t.Fatalf("BuildCaddyfile: %v", err)
	}
	text := string(content)
	wantBlock := "http://static.me.localhost:7799 {\n\tbind 0.0.0.0\n\n" +
		"\t@welocal_forwarded_host {\n\t\theader X-Forwarded-Host *\n\t\tremote_ip 127.0.0.1 ::1\n\t}\n" +
		"\trequest_header @welocal_forwarded_host Host {http.request.header.X-Forwarded-Host}\n" +
		"\tfile_server /srv/static\n}"
	if !strings.Contains(text, wantBlock) {
		t.Errorf("custom-only service block missing:\n%s", text)
	}
	if strings.Contains(text, "route {\n\t\treverse_proxy") {
		t.Errorf("custom-only service should not use default reverse_proxy route:\n%s", text)
	}
	if _, err := BuildCaddyfile(base, []ServiceRoute{{Name: "empty"}}, 7799); err == nil {
		t.Fatal("expected error when upstream and caddyfile are both empty")
	}
	if _, err := BuildCaddyfile(base, []ServiceRoute{{Name: "nul", Caddyfile: "respond \"ok\"\x00"}}, 7799); err == nil {
		t.Fatal("expected error for NUL in caddyfile")
	}
}

func TestValidateCaddyfile(t *testing.T) {
	base := loadBaseCaddyfile(t)
	valid, err := BuildCaddyfile(base, []ServiceRoute{
		{Name: "blog", Upstream: "127.0.0.1:8080"},
		{Name: "static", Caddyfile: "file_server /srv/static"},
	}, 7799)
	if err != nil {
		t.Fatalf("BuildCaddyfile: %v", err)
	}
	if err := ValidateCaddyfile(valid); err != nil {
		t.Fatalf("ValidateCaddyfile valid config: %v", err)
	}
	invalid, err := BuildCaddyfile(base, []ServiceRoute{
		{Name: "blog", Caddyfile: "not_a_real_directive foo"},
	}, 7799)
	if err != nil {
		t.Fatalf("BuildCaddyfile invalid: %v", err)
	}
	if err := ValidateCaddyfile(invalid); err == nil {
		t.Fatal("ValidateCaddyfile should reject unknown directive")
	}
}

func TestBuildCaddyfileHomeCustomKeepsWellKnownFirst(t *testing.T) {
	base := loadBaseCaddyfile(t)
	content, err := BuildCaddyfile(base, []ServiceRoute{
		{
			Name:      "@",
			Caddyfile: "handle {\n\trespond \"home\"\n}",
		},
	}, 7799)
	if err != nil {
		t.Fatalf("BuildCaddyfile: %v", err)
	}
	adapted := adaptCaddyfile(t, content)
	homeAt := strings.Index(adapted, `"handler":"welocal_home"`)
	customAt := strings.Index(adapted, `"handler":"static_response"`)
	if homeAt < 0 || customAt < 0 {
		t.Fatalf("adapted config missing handlers: %s", adapted)
	}
	if homeAt > customAt {
		t.Fatalf("well-known handler must precede custom homepage config:\n%s", adapted)
	}
}
