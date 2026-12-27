package tunnelhttp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
)

// NodeConfig configures one HTTP-over-tunnel node. A node may serve friends
// (Services), visit friends (OpenStream), or both.
type NodeConfig struct {
	// Domain is the logical suffix; empty means DefaultDomain.
	Domain string
	// OpenStream opens a raw stream to a friend label for outbound requests.
	OpenStream StreamOpener
	// Services maps <service> labels to inbound HTTP handlers.
	Services map[string]http.Handler
}

// Node combines outbound HTTP access and inbound service exposure.
type Node struct {
	client *Client
	host   *Host
}

// NewNode validates cfg and returns a Node.
func NewNode(cfg NodeConfig) (*Node, error) {
	client, err := NewClient(cfg.Domain, cfg.OpenStream)
	if err != nil {
		return nil, err
	}
	host, err := NewHost(HostConfig{Domain: cfg.Domain, Services: cfg.Services})
	if err != nil {
		return nil, err
	}
	return &Node{client: client, host: host}, nil
}

// Do sends req addressed to <service>.<friend>.<domain> or <friend>.<domain>
// through the friend's tunnel and returns the response.
func (n *Node) Do(req *http.Request) (*http.Response, error) {
	return n.client.Do(req)
}

// RoundTrip sends req over the friend's tunnel without stripping hop-by-hop
// headers, so reverse-proxy callers can tunnel WebSocket upgrades. The request
// URL host must be <service>.<friend>.<domain> or <friend>.<domain>.
func (n *Node) RoundTrip(req *http.Request) (*http.Response, error) {
	if req == nil || req.URL == nil {
		return nil, errors.New("tunnelhttp: nil request")
	}
	if req.URL.Scheme != "http" {
		return nil, fmt.Errorf("%w: unsupported scheme %q", ErrInvalidHost, req.URL.Scheme)
	}
	if _, _, err := parseHost(req.URL.Host, n.client.domain); err != nil {
		return nil, err
	}
	return n.client.transport.RoundTrip(req)
}

// SetServicesFunc installs a live inbound service provider consulted on every
// request.
func (n *Node) SetServicesFunc(fn func() map[string]http.Handler) {
	n.host.SetServicesFunc(fn)
}

// ServeListener serves inbound HTTP requests accepted from ln until ctx is
// canceled or ln stops.
func (n *Node) ServeListener(ctx context.Context, ln net.Listener) error {
	return n.host.ServeListener(ctx, ln)
}

// Close releases transport resources used by the node.
func (n *Node) Close() error {
	return n.client.Close()
}
