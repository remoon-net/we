package tunnelhttp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
)

// HostConfig configures inbound service dispatch by request Host.
type HostConfig struct {
	// Domain is the logical suffix; empty means DefaultDomain.
	Domain string
	// Services maps <service> labels to handlers.
	Services map[string]http.Handler
}

// Host dispatches inbound requests from friends to configured HTTP services.
type Host struct {
	domain string

	mu           sync.RWMutex
	services     map[string]http.Handler
	servicesFunc func() map[string]http.Handler
}

// NewHost validates cfg and creates an inbound host router.
func NewHost(cfg HostConfig) (*Host, error) {
	domain, err := normalizeDomain(cfg.Domain)
	if err != nil {
		return nil, err
	}
	services := make(map[string]http.Handler, len(cfg.Services))
	for name, handler := range cfg.Services {
		name = strings.ToLower(name)
		if name == "" {
			return nil, errors.New("tunnelhttp: empty service name")
		}
		if handler == nil {
			return nil, fmt.Errorf("tunnelhttp: service %q has nil handler", name)
		}
		if _, exists := services[name]; exists {
			return nil, fmt.Errorf("tunnelhttp: duplicate service %q", name)
		}
		services[name] = handler
	}
	return &Host{domain: domain, services: services}, nil
}

// SetServicesFunc installs a live inbound service provider consulted on every
// request. Passing nil falls back to the static Services map.
func (h *Host) SetServicesFunc(fn func() map[string]http.Handler) {
	h.mu.Lock()
	h.servicesFunc = fn
	h.mu.Unlock()
}

func (h *Host) lookupService(name string) (http.Handler, bool) {
	h.mu.RLock()
	fn := h.servicesFunc
	services := h.services
	h.mu.RUnlock()
	if fn != nil {
		services = fn()
	}
	for service, handler := range services {
		if strings.EqualFold(service, name) && handler != nil {
			return handler, true
		}
	}
	return nil, false
}

// Handler returns the service-dispatching HTTP handler. The request Host
// selects the service name.
func (h *Host) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		service, _, err := parseHost(r.Host, h.domain)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		handler, ok := h.lookupService(service)
		if !ok {
			http.Error(w, fmt.Sprintf("%v: %s", ErrUnknownService, service), http.StatusNotFound)
			return
		}
		handler.ServeHTTP(w, r)
	})
}

// ServeListener serves inbound HTTP requests accepted from ln until ctx is
// canceled or ln stops.
func (h *Host) ServeListener(ctx context.Context, ln net.Listener) error {
	if ln == nil {
		return errors.New("tunnelhttp: nil listener")
	}
	srv := &http.Server{Handler: h.Handler()}
	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Serve(ln)
	}()

	select {
	case <-ctx.Done():
		_ = srv.Close()
		<-errCh
		return ctx.Err()
	case serveErr := <-errCh:
		if errors.Is(serveErr, http.ErrServerClosed) {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return serveErr
	}
}
