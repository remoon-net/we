package tunnelhttp

import (
	"errors"
	"testing"
)

func TestParseHostFriendHomeAndServices(t *testing.T) {
	cases := []struct {
		hostport string
		domain   string
		service  string
		friend   string
	}{
		{"alice.we.localhost", DefaultDomain, "@", "alice"},
		{"alice.we.localhost:7799", DefaultDomain, "@", "alice"},
		{"ALICE.we.localhost.", DefaultDomain, "@", "alice"},
		{"blog.alice.we.localhost:7799", DefaultDomain, "blog", "alice"},
		{"home.alice.we.localhost:7799", DefaultDomain, "home", "alice"},
		{"alice.custom.localhost", "custom.localhost", "@", "alice"},
		{"api.alice.custom.localhost:8080", "custom.localhost", "api", "alice"},
	}
	for _, tc := range cases {
		service, friend, err := parseHost(tc.hostport, tc.domain)
		if err != nil {
			t.Errorf("parseHost(%q, %q) error: %v", tc.hostport, tc.domain, err)
			continue
		}
		if service != tc.service || friend != tc.friend {
			t.Errorf("parseHost(%q, %q) = %q, %q; want %q, %q", tc.hostport, tc.domain, service, friend, tc.service, tc.friend)
		}
	}
}

func TestParseHostRejectsInvalid(t *testing.T) {
	for _, hostport := range []string{
		"",
		"we.localhost",
		"a.b.c.we.localhost",
		"alice.other.localhost",
	} {
		if _, _, err := parseHost(hostport, DefaultDomain); !errors.Is(err, ErrInvalidHost) {
			t.Errorf("parseHost(%q) err = %v, want ErrInvalidHost", hostport, err)
		}
	}
}
