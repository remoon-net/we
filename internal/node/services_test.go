package node

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"remoon.net/we/internal/store"
)

func serviceKeys(handlers map[string]http.Handler) []string {
	keys := make([]string, 0, len(handlers))
	for k := range handlers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func TestCoordinatorServicesSync(t *testing.T) {
	fs := &fakeStore{
		services: []store.Service{
			{Name: "blog", Enabled: true},
			{Name: "docs", Enabled: false},
			{Name: "@", Enabled: true},
			{Name: "home", Enabled: true},
		},
	}
	fn := &fakeNode{}
	c := New(fn, fs)
	if err := c.Sync(); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	handlers := c.serviceHandlers()
	if keys := serviceKeys(handlers); !reflect.DeepEqual(keys, []string{"@", "blog", "home"}) {
		t.Fatalf("service keys = %v, want [@ blog home]", keys)
	}
	for key, handler := range handlers {
		if handler == nil {
			t.Errorf("service %q handler is nil", key)
		}
	}

	builds := c.serviceBuilds
	if err := c.Sync(); err != nil {
		t.Fatalf("second Sync: %v", err)
	}
	if c.serviceBuilds != builds {
		t.Fatalf("unchanged services rebuilt handlers")
	}

	// Enable docs, disable blog, remove @ and home.
	fs.services = []store.Service{
		{Name: "blog", Enabled: false},
		{Name: "docs", Enabled: true},
	}
	if err := c.Sync(); err != nil {
		t.Fatalf("Sync after service change: %v", err)
	}
	handlers = c.serviceHandlers()
	if keys := serviceKeys(handlers); !reflect.DeepEqual(keys, []string{"@", "docs"}) {
		t.Fatalf("service keys after change = %v", keys)
	}

	builds = c.serviceBuilds
	if err := c.HandleEvent(store.Event{Collection: store.CollectionServices, Action: store.ActionReload}); err != nil {
		t.Fatalf("reload event: %v", err)
	}
	if c.serviceBuilds != builds {
		t.Fatalf("reload with unchanged services rebuilt handlers")
	}
}

func TestServiceHandlersDoNotBlockOnCoordinatorLock(t *testing.T) {
	fs := &fakeStore{services: []store.Service{{Name: "blog", Enabled: true}}}
	c := New(&fakeNode{}, fs)
	if err := c.Sync(); err != nil {
		t.Fatalf("Sync: %v", err)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	done := make(chan map[string]http.Handler, 1)
	go func() {
		done <- c.serviceHandlers()
	}()
	select {
	case handlers := <-done:
		if keys := serviceKeys(handlers); !reflect.DeepEqual(keys, []string{"@", "blog"}) {
			t.Errorf("service keys = %v, want [@ blog]", keys)
		}
	case <-time.After(time.Second):
		t.Fatal("serviceHandlers blocked on coordinator lock")
	}
}

func TestServiceForwarderRewritesHost(t *testing.T) {
	type captured struct {
		method string
		host   string
		uri    string
		header http.Header
		body   string
	}
	var got captured
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = captured{
			method: r.Method,
			host:   r.Host,
			uri:    r.URL.RequestURI(),
			header: r.Header.Clone(),
			body:   string(body),
		}
		w.Header().Set("X-Upstream", "yes")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, "ok")
	}))
	t.Cleanup(srv.Close)
	_, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	fwd := NewServiceForwarder(srv.Listener.Addr().String())
	for _, tc := range []struct {
		targetHost string
		wantHost   string
	}{
		{"blog.me.localhost", "blog.me.localhost:" + port},
		{"me.localhost", "me.localhost:" + port},
	} {
		req := httptest.NewRequest(http.MethodPost, "http://blog.alice.we.localhost/hello?x=1", strings.NewReader("payload"))
		req.Host = "blog.alice.we.localhost"
		req.Header.Set("X-Req", "value")
		req.Header.Set("X-Forwarded-Host", "spoofed.example")
		rec := httptest.NewRecorder()
		fwd.Handler(tc.targetHost).ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated || rec.Header().Get("X-Upstream") != "yes" || rec.Body.String() != "ok" {
			t.Fatalf("response = %d %v %q", rec.Code, rec.Header(), rec.Body.String())
		}
		if got.method != http.MethodPost || got.host != tc.wantHost || got.uri != "/hello?x=1" || got.body != "payload" {
			t.Errorf("forwarded request = %+v, want host %q", got, tc.wantHost)
		}
		if got.header.Get("X-Req") != "value" {
			t.Errorf("forwarded headers = %v", got.header)
		}
		if want := "blog.alice.we.localhost"; got.header.Get("X-Forwarded-Host") != want {
			t.Errorf("forwarded X-Forwarded-Host = %q, want %q", got.header.Get("X-Forwarded-Host"), want)
		}
	}
}

func TestCoordinatorSetLocalPortRetargetsServices(t *testing.T) {
	var gotHost string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHost = r.Host
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	_, portStr, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}

	fs := &fakeStore{
		friends: []store.Friend{testFriend("f-alice", "alice")},
		profiles: []store.PolicyProfile{{
			ID: "p-default", Name: "默认", DirectPolicy: store.DirectPolicyAuto,
			AllowedServices: []string{"blog"}, IsDefault: true,
		}},
		services: []store.Service{{Name: "blog", Enabled: true}},
	}
	fn := &fakeNode{}
	c := New(fn, fs)
	if err := c.Sync(); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	fn.reset()
	if err := c.SetLocalPort(port); err != nil {
		t.Fatalf("SetLocalPort: %v", err)
	}
	handlers := c.serviceHandlers()
	req := httptest.NewRequest(http.MethodGet, "http://blog.alice.we.localhost/", nil)
	req.RemoteAddr = peerIPsByFriend(fs.friends)["f-alice"] + ":0"
	rec := httptest.NewRecorder()
	handlers["blog"].ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if want := "blog.me.localhost:" + portStr; gotHost != want {
		t.Errorf("host = %q, want %q", gotHost, want)
	}
}

func TestServiceForwarderUpstreamUnavailable(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	req := httptest.NewRequest(http.MethodGet, "http://blog.alice.we.localhost/", nil)
	req.Host = "blog.alice.we.localhost"
	rec := httptest.NewRecorder()
	NewServiceForwarder(addr).Handler("blog.me.localhost").ServeHTTP(rec, req)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502; body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "local_route_unavailable") {
		t.Errorf("body = %q", rec.Body.String())
	}
}
