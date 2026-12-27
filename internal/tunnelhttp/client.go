package tunnelhttp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"

	"remoon.net/we-local/sdk"
)

// StreamOpener opens one raw tunnel stream to a friend label. sdk.Node's
// OpenStream method satisfies it.
type StreamOpener func(ctx context.Context, friend string) (net.Conn, error)

// Client sends requests addressed to <service>.<friend>.<domain> or
// <friend>.<domain> (implicit homepage service "@") through a friend's tunnel
// stream as HTTP/1.1.
type Client struct {
	domain     string
	openStream StreamOpener
	transport  *http.Transport
}

// NewClient validates domain and creates an outbound client.
func NewClient(domain string, openStream StreamOpener) (*Client, error) {
	normalized, err := normalizeDomain(domain)
	if err != nil {
		return nil, err
	}
	c := &Client{domain: normalized, openStream: openStream}
	c.transport = &http.Transport{
		Proxy:             nil,
		DisableKeepAlives: true,
		DialContext:       c.dialContext,
	}
	return c, nil
}

func (c *Client) dialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	_, friend, err := parseHost(addr, c.domain)
	if err != nil {
		return nil, err
	}
	if c.openStream == nil {
		return nil, fmt.Errorf("%w: %s", ErrUnknownFriend, friend)
	}
	stream, err := c.openStream(ctx, friend)
	if err != nil {
		if errors.Is(err, sdk.ErrUnknownPeer) {
			return nil, fmt.Errorf("%w: %s", ErrUnknownFriend, friend)
		}
		return nil, fmt.Errorf("tunnelhttp: open stream %q: %w", friend, err)
	}
	return stream, nil
}

// Do sends req over the friend's tunnel and returns the peer response.
func (c *Client) Do(req *http.Request) (*http.Response, error) {
	if req == nil || req.URL == nil {
		return nil, errors.New("tunnelhttp: nil request")
	}
	if req.URL.Scheme != "http" {
		return nil, fmt.Errorf("%w: unsupported scheme %q", ErrInvalidHost, req.URL.Scheme)
	}
	if _, _, err := parseHost(req.URL.Host, c.domain); err != nil {
		return nil, err
	}
	removeHopByHopHeaders(req.Header)
	return c.transport.RoundTrip(req)
}

// Close releases idle transport resources.
func (c *Client) Close() error {
	c.transport.CloseIdleConnections()
	return nil
}

var hopByHopHeaders = []string{
	"Connection",
	"Keep-Alive",
	"Proxy-Authenticate",
	"Proxy-Authorization",
	"Te",
	"Trailer",
	"Transfer-Encoding",
	"Upgrade",
}

func removeHopByHopHeaders(h http.Header) {
	for _, f := range h.Values("Connection") {
		for _, sf := range strings.Split(f, ",") {
			if sf = strings.TrimSpace(sf); sf != "" {
				h.Del(sf)
			}
		}
	}
	for _, k := range hopByHopHeaders {
		h.Del(k)
	}
}
