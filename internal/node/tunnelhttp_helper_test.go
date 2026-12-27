package node

import (
	"net/http"
	"testing"

	"remoon.net/we-local/sdk"

	"remoon.net/we/internal/tunnelhttp"
)

func tunnelHTTPClient(t *testing.T, node *sdk.Node) *tunnelhttp.Node {
	t.Helper()
	client, err := tunnelhttp.NewNode(tunnelhttp.NodeConfig{
		Domain:     "we.localhost",
		OpenStream: node.OpenStream,
	})
	if err != nil {
		t.Fatalf("tunnelhttp.NewNode: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

type nodeWithHTTP struct {
	*sdk.Node
	client *tunnelhttp.Node
}

func (n *nodeWithHTTP) Do(req *http.Request) (*http.Response, error) {
	return n.client.Do(req)
}

func pairTunnelNode(t *testing.T, node *sdk.Node) *nodeWithHTTP {
	t.Helper()
	return &nodeWithHTTP{Node: node, client: tunnelHTTPClient(t, node)}
}
