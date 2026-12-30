// Package client is a small browser's side of the protocol, for the tests and the load test.
package client

import (
	"context"
	"net"
	"net/http"

	"github.com/coder/websocket"

	"gameshed/multiplayer/protocol"
)

// Client is one connection.
type Client struct{ WS *websocket.Conn }

// Options is how to connect.
type Options struct {
	Origin     string
	Forwarded  string // an address to claim, as Caddy would
	ReadBuffer int    // the socket's, to make a slow player
}

// Dial connects to a service at a ws:// address ending in /v1. The response is for a refusal.
func Dial(ctx context.Context, url string, o Options) (*Client, *http.Response, error) {
	header := http.Header{}
	if o.Origin != "" {
		header.Set("Origin", o.Origin)
	}
	if o.Forwarded != "" {
		header.Set("X-Forwarded-For", o.Forwarded)
	}
	transport := &http.Transport{DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		c, err := (&net.Dialer{}).DialContext(ctx, network, addr)
		if tcp, ok := c.(*net.TCPConn); ok && o.ReadBuffer > 0 {
			tcp.SetReadBuffer(o.ReadBuffer)
		}
		return c, err
	}}
	ws, response, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: header, HTTPClient: &http.Client{Transport: transport}})
	if err != nil {
		return nil, response, err
	}
	ws.SetReadLimit(1 << 20)
	return &Client{ws}, response, nil
}

// SendRaw sends bytes as one binary message.
func (c *Client) SendRaw(ctx context.Context, b []byte) error {
	return c.WS.Write(ctx, websocket.MessageBinary, b)
}

// Send sends a message.
func (c *Client) Send(ctx context.Context, m protocol.ClientMessage) error {
	return c.SendRaw(ctx, protocol.AppendClient(nil, m))
}

// Hello says who is here.
func (c *Client) Hello(ctx context.Context, build [protocol.BuildSize]byte, have uint64, ticket []byte) error {
	return c.Send(ctx, protocol.ClientMessage{Type: protocol.Hello, Build: build, Have: have, Data: ticket})
}

// Next reads the next message.
func (c *Client) Next(ctx context.Context) (protocol.ServerMessage, []byte, error) {
	_, b, err := c.WS.Read(ctx)
	if err != nil {
		return protocol.ServerMessage{}, nil, err
	}
	m, err := protocol.DecodeServer(b)
	return m, b, err
}

// Close drops the connection without ceremony, as a lost network does.
func (c *Client) Close() { c.WS.CloseNow() }
