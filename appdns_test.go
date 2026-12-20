package main

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

func TestIsAppHost(t *testing.T) {
	for host, want := range map[string]bool{
		"roblox.com": true, "sin4-128-116-50-3.Roblox.com.": true, "a.b.discord.gg": true,
		"notroblox.com": false, "roblox.com.evil.net": false, "x&y.roblox.com": false, "": false,
	} {
		if isAppHost(host) != want {
			t.Errorf("isAppHost(%q) = %v", host, !want)
		}
	}
}

// The system's own DNS code must understand the answers.
func TestAppDNS(t *testing.T) {
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	go serveAppDNS(conn)
	r := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "udp", conn.LocalAddr().String())
	}}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for network, want := range map[string]string{"ip4": "127.0.0.1", "ip6": "::1"} {
		ips, err := r.LookupIP(ctx, network, "lms-aws-eu-central-1.roblox.com.")
		if err != nil || len(ips) != 1 || ips[0].String() != want {
			t.Fatalf("%s: %v %v", network, ips, err)
		}
	}
	if ips, err := r.LookupIP(ctx, "ip4", "example.com."); err == nil {
		t.Fatal("other names must be refused, got", ips)
	}
	if answerAppDNS([]byte(strings.Repeat("\x00", 5))) != nil {
		t.Fatal("short packet")
	}
}
