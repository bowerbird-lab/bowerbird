package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type StdioBridgeConfig struct {
	Endpoint string
	Token    string
}

type bearerRoundTripper struct {
	base  http.RoundTripper
	token string
}

func (rt *bearerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	if rt.token != "" {
		clone.Header.Set("Authorization", "Bearer "+rt.token)
	}
	base := rt.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(clone)
}

func ResolveBridgeEndpoint(explicit string, defaultPort int) string {
	if ep := strings.TrimSpace(explicit); ep != "" {
		return ep
	}
	if ep := strings.TrimSpace(os.Getenv("BOWERBIRD_MCP_ENDPOINT")); ep != "" {
		return ep
	}
	port := defaultPort
	if port <= 0 {
		port = DefaultMCPPort
	}
	if envPort := strings.TrimSpace(os.Getenv("BOWERBIRD_MCP_PORT")); envPort != "" {
		if p, err := strconv.Atoi(envPort); err == nil && p > 0 {
			port = p
		}
	} else if envPort := strings.TrimSpace(os.Getenv("BOWERBIRD_API_PORT")); envPort != "" {
		if p, err := strconv.Atoi(envPort); err == nil && p > 0 {
			port = p
		}
	}
	return fmt.Sprintf("http://127.0.0.1:%d/mcp", port)
}

func ResolveBridgeToken(explicit string) string {
	if tok := strings.TrimSpace(explicit); tok != "" {
		return tok
	}
	return strings.TrimSpace(os.Getenv("BOWERBIRD_MCP_TOKEN"))
}

func RunStdioBridge(ctx context.Context, cfg StdioBridgeConfig) error {
	endpoint := ResolveBridgeEndpoint(cfg.Endpoint, DefaultMCPPort)
	token := ResolveBridgeToken(cfg.Token)

	httpClient := &http.Client{}
	if token != "" {
		httpClient.Transport = &bearerRoundTripper{
			base:  http.DefaultTransport,
			token: token,
		}
	}

	remoteTransport := &mcp.StreamableClientTransport{
		Endpoint:   endpoint,
		HTTPClient: httpClient,
	}
	remoteConn, err := remoteTransport.Connect(ctx)
	if err != nil {
		return fmt.Errorf("connect to Bowerbird MCP at %s: %w", endpoint, err)
	}
	defer remoteConn.Close()

	stdioConn, err := (&mcp.StdioTransport{}).Connect(ctx)
	if err != nil {
		return fmt.Errorf("connect stdio transport: %w", err)
	}
	defer stdioConn.Close()

	return pumpConnections(ctx, stdioConn, remoteConn)
}

func pumpConnections(ctx context.Context, local, remote mcp.Connection) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	errCh := make(chan error, 2)
	forward := func(src, dst mcp.Connection) {
		for {
			msg, err := src.Read(ctx)
			if err != nil {
				errCh <- err
				return
			}
			if err := dst.Write(ctx, msg); err != nil {
				errCh <- err
				return
			}
		}
	}

	go forward(local, remote)
	go forward(remote, local)

	var firstErr error
	select {
	case err := <-errCh:
		firstErr = err
	case <-ctx.Done():
		firstErr = ctx.Err()
	}

	cancel()
	_ = local.Close()
	_ = remote.Close()

	if errors.Is(firstErr, io.EOF) || errors.Is(firstErr, context.Canceled) {
		return nil
	}
	return firstErr
}
