package httputil

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// NewClient: HTTP/HTTPS/SOCKS5/SOCKS5h — нативно, SOCKS4 — собственный диалер.
// Локальные/приватные адреса и NO_PROXY идут напрямую (Ollama не ломается прокси).
func NewClient(proxyURL string, timeout time.Duration) (*http.Client, error) {
	tr := &http.Transport{
		MaxIdleConns:        16,
		IdleConnTimeout:     90 * time.Second,
		TLSHandshakeTimeout: 15 * time.Second,
	}
	if proxyURL != "" {
		u, err := url.Parse(proxyURL)
		if err != nil || u.Hostname() == "" {
			return nil, fmt.Errorf("invalid PROXY_URL: %q", proxyURL)
		}
		bypass := parseBypass(os.Getenv("NO_PROXY"))
		switch strings.ToLower(u.Scheme) {
		case "http", "https", "socks5", "socks5h":
			tr.Proxy = func(r *http.Request) (*url.URL, error) {
				if bypassed(r.URL.Hostname(), bypass) {
					return nil, nil
				}
				return u, nil
			}
		case "socks4", "socks4a":
			port := u.Port()
			if port == "" {
				port = "1080"
			}
			user := ""
			if u.User != nil {
				user = u.User.Username()
			}
			d := &socks4Dialer{addr: net.JoinHostPort(u.Hostname(), port), user: user, bypass: bypass}
			tr.DialContext = d.DialContext
		default:
			return nil, fmt.Errorf("unsupported proxy scheme: %q", u.Scheme)
		}
	}
	return &http.Client{Transport: tr, Timeout: timeout}, nil
}

func parseBypass(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func bypassed(host string, list []string) bool {
	host = strings.ToLower(host)
	if host == "localhost" || host == "host.docker.internal" {
		return true
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()) {
		return true
	}
	for _, p := range list {
		if p == "*" || host == p || strings.HasSuffix(host, "."+strings.TrimPrefix(p, ".")) {
			return true
		}
	}
	return false
}

type socks4Dialer struct {
	addr, user string
	bypass     []string
}

func (d *socks4Dialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	var dialer net.Dialer
	if bypassed(host, d.bypass) {
		return dialer.DialContext(ctx, network, addr)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return nil, fmt.Errorf("socks4: invalid port %q", portStr)
	}
	conn, err := dialer.DialContext(ctx, "tcp", d.addr)
	if err != nil {
		return nil, err
	}
	if dl, ok := ctx.Deadline(); ok {
		conn.SetDeadline(dl)
	} else {
		conn.SetDeadline(time.Now().Add(30 * time.Second))
	}

	ip := net.ParseIP(host).To4()
	if ip == nil {
		if ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", host); err == nil && len(ips) > 0 {
			ip = ips[0].To4()
		}
	}
	req := []byte{0x04, 0x01, byte(port >> 8), byte(port)}
	if ip != nil {
		req = append(req, ip...)
	} else {
		req = append(req, 0, 0, 0, 1) // SOCKS4a: hostname ниже
	}
	req = append(req, d.user...)
	req = append(req, 0)
	if ip == nil {
		req = append(req, host...)
		req = append(req, 0)
	}
	if _, err := conn.Write(req); err != nil {
		conn.Close()
		return nil, err
	}
	resp := make([]byte, 8)
	if _, err := io.ReadFull(conn, resp); err != nil {
		conn.Close()
		return nil, err
	}
	if resp[1] != 0x5A {
		conn.Close()
		return nil, fmt.Errorf("socks4: proxy rejected request (code %d)", resp[1])
	}
	conn.SetDeadline(time.Time{})
	return conn, nil
}