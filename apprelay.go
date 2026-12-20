package main

import (
	"bufio"
	"context"
	"net"
	"strings"
	"sync"
	"time"
)

// Some programs ignore the system proxy (Roblox is one). For their domains the
// system can be told to ask fragma's own little DNS server, which answers with
// this machine. Here fragma relays the TLS connection: it reads the name from
// the ClientHello, looks up the real address over DNS-over-HTTPS and forwards
// the connection, fragmented.

// appDomains are handled together with all their subdomains.
var appDomains = []string{"discord.com", "discord.gg", "discordapp.com", "discordapp.net", "roblox.com"}

// cachedResolver remembers answers for ten minutes, so that only the first
// connection to a name waits for the lookup. Empty answers are not kept.
func cachedResolver(resolve func(context.Context, string) []net.IP) func(context.Context, string) []net.IP {
	var mu sync.Mutex
	m := map[string]cached{}
	return func(ctx context.Context, host string) []net.IP {
		mu.Lock()
		c, ok := m[host]
		mu.Unlock()
		if ok && time.Since(c.at) < 10*time.Minute {
			return c.ips
		}
		ips := resolve(ctx, host)
		if len(ips) > 0 {
			mu.Lock()
			m[host] = cached{ips, time.Now()}
			mu.Unlock()
		}
		return ips
	}
}

// isAppHost reports whether host is a well formed name under appDomains.
func isAppHost(host string) bool {
	host = normalizeHost(host)
	if host == "" || strings.Trim(host, "abcdefghijklmnopqrstuvwxyz0123456789-_.") != "" {
		return false
	}
	for _, d := range appDomains {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

// Earlier versions used a marked block in the hosts file instead.
const (
	hostsBegin = "# fragma begin (remove with: fragma apps off)"
	hostsEnd   = "# fragma end"
)

// removeBlock returns the hosts file content without that block.
func removeBlock(content string) string {
	var out, held strings.Builder // held: lines after a begin marker, until its end
	inside := false
	for _, line := range strings.SplitAfter(content, "\n") {
		switch t := strings.TrimSpace(line); {
		case t == hostsBegin:
			inside = true
		case inside && t == hostsEnd:
			inside = false
			held.Reset()
		case inside:
			held.WriteString(line)
		default:
			out.WriteString(line)
		}
	}
	out.WriteString(held.String()) // no end marker: do not throw lines away
	return out.String()
}

// handleDirect serves a program that connected to us believing we are the
// server. Only names under appDomains are relayed.
func (p *proxy) handleDirect(client net.Conn) {
	defer client.Close()
	br := bufio.NewReader(client)
	client.SetReadDeadline(time.Now().Add(10 * time.Second))
	first, err := readRecord(br)
	if err != nil {
		return
	}
	host, _, ok := findSNI(first)
	if !ok || !isAppHost(host) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var up net.Conn
	var addr string
	// p.resolve, never the system resolver: that one now answers with our own address.
	for i, ip := range p.resolve(ctx, normalizeHost(host)) {
		if i == 3 {
			break
		}
		addr = net.JoinHostPort(ip.String(), p.tlsPort)
		if up, err = p.dialContext(ctx, addr); err == nil {
			break
		}
	}
	if up == nil || err != nil {
		return
	}
	up, resp, err := p.sendHello(up, first, addr, func() (net.Conn, error) { return p.dialContext(ctx, addr) })
	if err != nil {
		return
	}
	defer up.Close()
	if len(resp) > 0 {
		if _, err := client.Write(resp); err != nil {
			return
		}
	}
	client.SetReadDeadline(time.Time{})
	pipe(client, br, up)
}

func (p *proxy) serveDirect(ln net.Listener) {
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go p.handleDirect(c)
	}
}
