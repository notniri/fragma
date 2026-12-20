package main

import (
	"encoding/binary"
	"net"
	"strings"
)

// answerAppDNS answers one DNS query for a name under appDomains with the
// address of this machine, where the relay listens. Anything else is refused:
// this is not a general resolver. Returns nil for packets that are not a query.
func answerAppDNS(q []byte) []byte {
	if len(q) < 12 || q[2]&0x80 != 0 || binary.BigEndian.Uint16(q[4:]) != 1 {
		return nil
	}
	var labels []string
	p := 12
	for {
		if p >= len(q) {
			return nil
		}
		n := int(q[p])
		p++
		if n == 0 {
			break
		}
		if n > 63 || p+n > len(q) {
			return nil
		}
		labels = append(labels, string(q[p:p+n]))
		p += n
	}
	if p+4 > len(q) {
		return nil
	}
	qtype := binary.BigEndian.Uint16(q[p:])
	p += 4

	// header (same id, response, one question) followed by the question as asked
	r := append([]byte{q[0], q[1], 0x84 | q[2]&0x01, 0x80, 0, 1, 0, 0, 0, 0, 0, 0}, q[12:p]...)
	if !isAppHost(strings.Join(labels, ".")) {
		r[3] |= 5 // refused
		return r
	}
	var ip []byte
	switch qtype {
	case 1: // A
		ip = []byte{127, 0, 0, 1}
	case 28: // AAAA
		ip = net.IPv6loopback
	default: // the name exists but has no such record
		return r
	}
	r[7] = 1
	// name: pointer to the question; class IN; TTL 30 s
	r = append(r, 0xc0, 12, byte(qtype>>8), byte(qtype), 0, 1, 0, 0, 0, 30, 0, byte(len(ip)))
	return append(r, ip...)
}

func serveAppDNS(conn net.PacketConn) {
	buf := make([]byte, 4096)
	for {
		n, addr, err := conn.ReadFrom(buf)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			// Windows reports a client that went away as a read error
			if strings.Contains(err.Error(), "forcibly closed") {
				continue
			}
			return
		}
		if r := answerAppDNS(buf[:n]); r != nil {
			conn.WriteTo(r, addr)
		}
	}
}

// appDNS runs the DNS server for the name resolution rule while apps are on,
// next to the relay listeners (see appRelay).
type appDNS struct {
	listen func(network, addr string) (net.PacketConn, error)
	report func(error)
	conn   net.PacketConn
	failed bool
}

// update opens or closes the server to match on; call it again to retry.
func (d *appDNS) update(on bool) {
	if !on {
		if d.conn != nil {
			d.conn.Close()
			d.conn = nil
		}
		return
	}
	if d.conn != nil {
		return
	}
	c, err := d.listen("udp", "127.0.0.1:53")
	if err != nil {
		if !d.failed && d.report != nil {
			d.report(err) // once, not at every retry
		}
		d.failed = true
		return
	}
	d.failed = false
	d.conn = c
	go serveAppDNS(c)
}
