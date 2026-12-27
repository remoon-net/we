package mobileui

import (
	"fmt"
	"strings"

	"remoon.net/we/internal/store"
	"remoon.net/we/internal/userprefs"
)

// EntryKind tells which section an entry belongs to.
type EntryKind string

const (
	KindAdmin   EntryKind = "admin"
	KindHome    EntryKind = "home"
	KindService EntryKind = "service"
)

// Entry is one tappable link on the native home screen.
type Entry struct {
	Key      string
	Kind     EntryKind
	Title    string
	Subtitle string
	URL      string
}

// VisibleServices returns the enabled services except the special "@"
// homepage proxy.
func VisibleServices(services []store.Service) []store.Service {
	out := make([]store.Service, 0, len(services))
	for _, svc := range services {
		if !svc.Enabled || svc.Name == "@" {
			continue
		}
		out = append(out, svc)
	}
	return out
}

// BuildEntries turns store records into the native entry list: local
// management links first, then enabled services. port is the local service
// port; invalid values fall back to the default port. adminURL overrides the
// management link when non-empty.
func BuildEntries(services []store.Service, port int, adminURL string) []Entry {
	if userprefs.ValidatePort(port) != nil {
		port = userprefs.DefaultPort
	}
	if adminURL == "" {
		adminURL = fmt.Sprintf("http://we-net.localhost:%d", port)
	}
	entries := []Entry{
		{Key: "admin", Kind: KindAdmin, Title: "管理页", Subtitle: "we-net.localhost", URL: adminURL},
		{Key: "home", Kind: KindHome, Title: "我的主页", Subtitle: "we.localhost", URL: fmt.Sprintf("http://we.localhost:%d", port)},
	}
	for _, svc := range VisibleServices(services) {
		title := strings.TrimSpace(svc.Title)
		if title == "" {
			title = svc.Name
		}
		entries = append(entries, Entry{
			Key:      "service:" + svc.Name,
			Kind:     KindService,
			Title:    title,
			Subtitle: fmt.Sprintf("%s.we-net.localhost", svc.Name),
			URL:      fmt.Sprintf("http://%s.we-net.localhost:%d", svc.Name, port),
		})
	}
	return entries
}

// FilterKind returns the entries of one kind, keeping order.
func FilterKind(entries []Entry, kind EntryKind) []Entry {
	out := make([]Entry, 0, len(entries))
	for _, e := range entries {
		if e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}
