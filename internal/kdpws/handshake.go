package kdpws

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// Both peers use the RFC 6455 challenge format, without extensions.
	websocketVersion = "13"
	websocketGUID    = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
	nonceBytes       = 16

	// Bound connection setup even when the caller has no deadline.
	handshakeTimeout = 5 * time.Second
)

// Dial connects to a local ws URL. The context covers the handshake only.
func Dial(ctx context.Context, address string) (*Conn, error) {
	endpoint, err := url.Parse(address)
	if err != nil || endpoint.Scheme != "ws" || endpoint.User != nil ||
		endpoint.Fragment != "" || !Local(endpoint.Host) {
		return nil, errors.New("expected loopback ws URL")
	}

	ctx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()

	port := endpoint.Port()
	if port == "" {
		port = "80"
	}
	peer := net.JoinHostPort(endpoint.Hostname(), port)
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", peer)
	if err != nil {
		return nil, err
	}

	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	reader := bufio.NewReader(conn)
	err = handshake(conn, reader, endpoint)
	if !stop() || err != nil {
		_ = conn.Close()

		return nil, errors.Join(err, ctx.Err())
	}

	return start(conn, reader, client), nil
}

// Upgrade accepts a local WebSocket request or writes an HTTP error.
func Upgrade(w http.ResponseWriter, r *http.Request) *Conn {
	if !Allowed(r) {
		http.Error(w, "forbidden", http.StatusForbidden)

		return nil
	}

	key := r.Header.Get("Sec-WebSocket-Key")
	raw, err := base64.StdEncoding.DecodeString(key)
	uniqueKey := len(r.Header.Values("Sec-WebSocket-Key")) == 1
	validKey := uniqueKey && err == nil && len(raw) == nonceBytes
	validHTTP := r.Method == http.MethodGet && r.ProtoMajor == 1 && r.ProtoMinor >= 1
	validVersion := r.Header.Get("Sec-WebSocket-Version") == websocketVersion

	if !validHTTP || !upgrade(r.Header) || !validKey || !validVersion {
		w.Header().Set("Sec-WebSocket-Version", websocketVersion)
		http.Error(w, "invalid websocket upgrade", http.StatusBadRequest)

		return nil
	}

	conn, rw, err := http.NewResponseController(w).Hijack()
	if err != nil {
		http.Error(w, "upgrade unavailable", http.StatusInternalServerError)

		return nil
	}

	_ = conn.SetDeadline(time.Now().Add(writeTimeout))
	reply := "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\n" +
		"Upgrade: websocket\r\nSec-WebSocket-Accept: " + accept(key) + "\r\n\r\n"
	_, err = rw.WriteString(reply)
	if err != nil || rw.Flush() != nil {
		_ = conn.Close()

		return nil
	}

	return start(conn, rw.Reader, server)
}

// Local checks a loopback authority, without resolving untrusted DNS names.
func Local(host string) bool {
	u, err := url.Parse("http://" + host)
	if err != nil || u.Host != host || u.User != nil {
		return false
	}

	return strings.EqualFold(u.Hostname(), "localhost") || net.ParseIP(u.Hostname()).IsLoopback()
}

// Allowed restricts browser access to the loopback dashboard's own origin.
func Allowed(r *http.Request) bool {
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !net.ParseIP(peer).IsLoopback() {
		return false
	}

	origins := r.Header.Values("Origin")
	local := len(origins) == 1 && origins[0] == "http://"+r.Host

	return Local(r.Host) && (len(origins) == 0 || local)
}

// handshake verifies that the server accepted exactly the requested protocol.
func handshake(conn net.Conn, reader *bufio.Reader, endpoint *url.URL) error {
	var nonce [nonceBytes]byte
	rand.Read(nonce[:])
	key := base64.StdEncoding.EncodeToString(nonce[:])

	req := &http.Request{
		Method: http.MethodGet,
		Host:   endpoint.Host,
		URL:    endpoint,
		Header: make(http.Header),
	}
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Sec-WebSocket-Key", key)
	req.Header.Set("Sec-WebSocket-Version", websocketVersion)
	if err := req.Write(conn); err != nil {
		return err
	}

	resp, err := http.ReadResponse(reader, req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusSwitchingProtocols || !upgrade(resp.Header) ||
		resp.Header.Get("Sec-WebSocket-Accept") != accept(key) ||
		resp.Header.Get("Sec-WebSocket-Extensions") != "" ||
		resp.Header.Get("Sec-WebSocket-Protocol") != "" {
		return errors.New("invalid websocket handshake: " + resp.Status)
	}

	return nil
}

// accept computes the RFC 6455 response to the client's challenge.
func accept(key string) string {
	sum := sha1.Sum([]byte(key + websocketGUID))

	return base64.StdEncoding.EncodeToString(sum[:])
}

// upgrade accepts Connection tokens split across multiple header lines.
func upgrade(header http.Header) bool {
	if !strings.EqualFold(header.Get("Upgrade"), "websocket") {
		return false
	}

	for _, line := range header.Values("Connection") {
		for token := range strings.SplitSeq(line, ",") {
			if strings.EqualFold(strings.TrimSpace(token), "upgrade") {
				return true
			}
		}
	}

	return false
}
