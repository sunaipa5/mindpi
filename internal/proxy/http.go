package proxy

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/sunaipa5/mindpi/internal/dialer"
)

func handleHTTP(client net.Conn, r *bufio.Reader, d *dialer.Dialer) error {
	line, err := r.ReadString('\n')
	if err != nil {
		return err
	}
	line = strings.TrimRight(line, "\r\n")
	parts := strings.SplitN(line, " ", 3)
	if len(parts) != 3 {
		return fmt.Errorf("invalid request line")
	}
	method, target, version := parts[0], parts[1], parts[2]
	if method == "CONNECT" {
		return handleHTTPConnect(client, r, target, d)
	}
	return handleHTTPPlain(client, r, method, target, version, d)
}

func handleHTTPConnect(client net.Conn, r *bufio.Reader, target string, d *dialer.Dialer) error {
	if _, _, err := net.SplitHostPort(target); err != nil {
		target = net.JoinHostPort(target, "443")
	}
	for {
		h, err := r.ReadString('\n')
		if err != nil {
			return err
		}
		if strings.TrimRight(h, "\r\n") == "" {
			break
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	up, err := d.DialContext(ctx, "tcp", target)
	if err != nil {
		client.Write([]byte("HTTP/1.1 502 Bad Gateway\r\n\r\n"))
		return fmt.Errorf("connect %s: %w", target, err)
	}
	defer up.Close()
	client.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))
	pipe(client, r, up)
	return nil
}

func handleHTTPPlain(client net.Conn, r *bufio.Reader, method, target, version string, d *dialer.Dialer) error {
	u, err := url.Parse(target)
	if err != nil || u.Host == "" {
		client.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
		return fmt.Errorf("url: %v", err)
	}
	host := u.Hostname()
	port := u.Port()
	if port == "" {
		port = "80"
	}
	path := u.RequestURI()
	if path == "" {
		path = "/"
	}
	var headers []string
	for {
		h, err := r.ReadString('\n')
		if err != nil {
			return err
		}
		h = strings.TrimRight(h, "\r\n")
		if h == "" {
			break
		}
		headers = append(headers, h)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	up, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, port))
	if err != nil {
		client.Write([]byte("HTTP/1.1 502 Bad Gateway\r\n\r\n"))
		return err
	}
	defer up.Close()
	var buf bytes.Buffer
	size := len(method) + len(path) + len(version) + 32
	for _, h := range headers {
		size += len(h) + 2
	}
	buf.Grow(size)

	buf.WriteString(method)
	buf.WriteByte(' ')
	buf.WriteString(path)
	buf.WriteByte(' ')
	buf.WriteString(version)
	buf.WriteString("\r\n")
	for _, h := range headers {
		buf.WriteString(h)
		buf.WriteString("\r\n")
	}
	buf.WriteString("Connection: close\r\n\r\n")

	if _, err := up.Write(buf.Bytes()); err != nil {
		return err
	}
	pipe(client, r, up)
	return nil
}
