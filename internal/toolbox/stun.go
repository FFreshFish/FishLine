package toolbox

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"
)

const (
	stunBindingRequest  uint16 = 0x0001
	stunBindingResponse uint16 = 0x0101
	stunMagicCookie     uint32 = 0x2112A442
	stunAttrMapped      uint16 = 0x0001
	stunAttrXorMapped   uint16 = 0x0020
)

// DefaultSTUNServers are public RFC 5389 STUN endpoints used for dual-server
// NAT mapping comparison.
var DefaultSTUNServers = []string{
	"stun.miwifi.com:3478",
	"stun.cloudflare.com:3478",
	"stun.l.google.com:19302",
}

// STUNResult summarizes external UDP mapping and inferred NAT behavior.
type STUNResult struct {
	LocalAddr   string        `json:"localAddr"`
	Mapped1     string        `json:"mapped1,omitempty"`
	Mapped2     string        `json:"mapped2,omitempty"`
	Server1     string        `json:"server1"`
	Server2     string        `json:"server2,omitempty"`
	NATType     string        `json:"natType"`
	RTT         time.Duration `json:"rtt"`
	Reachable   bool          `json:"reachable"`
}

// RunNATTest sends RFC 5389 STUN binding probes from a single UDP socket to two
// distinct STUN servers and compares the observed external IP:port mappings.
func RunNATTest(ctx context.Context, server string) (STUNResult, error) {
	ctx, cancel := withDefaultTimeout(ctx, 8*time.Second)
	defer cancel()

	s1 := strings.TrimSpace(server)
	s2 := DefaultSTUNServers[1]
	if s1 == "" {
		s1 = DefaultSTUNServers[0]
	} else if s1 == s2 {
		s2 = DefaultSTUNServers[2]
	}

	pc, err := net.ListenPacket("udp4", ":0")
	if err != nil {
		return STUNResult{}, err
	}
	defer pc.Close()

	res := STUNResult{
		LocalAddr: pc.LocalAddr().String(),
		Server1:   s1,
		Server2:   s2,
	}

	start := time.Now()
	m1, err := stunProbe(ctx, pc, s1)
	res.RTT = time.Since(start)
	if err != nil {
		res.NATType = "UDP Blocked / Unreachable"
		return res, err
	}
	res.Reachable = true
	res.Mapped1 = m1

	m2, err2 := stunProbe(ctx, pc, s2)
	if err2 != nil {
		res.NATType = "Cone / Single-Endpoint Verified"
		return res, nil
	}
	res.Mapped2 = m2

	h1, p1, _ := net.SplitHostPort(m1)
	h2, p2, _ := net.SplitHostPort(m2)
	lh, _, _ := net.SplitHostPort(res.LocalAddr)
	switch {
	case h1 == lh && m1 == m2:
		res.NATType = "Open Internet (No NAT)"
	case m1 == m2:
		res.NATType = "Endpoint-Independent Mapping (Cone NAT)"
	case h1 == h2 && p1 != p2:
		res.NATType = "Symmetric NAT (Port-Varying)"
	default:
		res.NATType = "Symmetric NAT (Multi-IP)"
	}
	return res, nil
}

func buildSTUNRequest() ([]byte, [12]byte, error) {
	var txID [12]byte
	if _, err := rand.Read(txID[:]); err != nil {
		return nil, txID, err
	}
	pkt := make([]byte, 20)
	binary.BigEndian.PutUint16(pkt[0:2], stunBindingRequest)
	binary.BigEndian.PutUint16(pkt[2:4], 0)
	binary.BigEndian.PutUint32(pkt[4:8], stunMagicCookie)
	copy(pkt[8:20], txID[:])
	return pkt, txID, nil
}

func parseSTUNResponse(buf []byte, txID [12]byte) (string, error) {
	if len(buf) < 20 {
		return "", errors.New("short STUN packet")
	}
	if binary.BigEndian.Uint16(buf[0:2]) != stunBindingResponse {
		return "", errors.New("not a STUN binding response")
	}
	if binary.BigEndian.Uint32(buf[4:8]) != stunMagicCookie {
		return "", errors.New("invalid STUN magic cookie")
	}
	if string(buf[8:20]) != string(txID[:]) {
		return "", errors.New("STUN transaction ID mismatch")
	}
	msgLen := int(binary.BigEndian.Uint16(buf[2:4]))
	end := min(20+msgLen, len(buf))
	var fallback string
	for off := 20; off+4 <= end; {
		attrType := binary.BigEndian.Uint16(buf[off : off+2])
		attrLen := int(binary.BigEndian.Uint16(buf[off+2 : off+4]))
		valStart := off + 4
		valEnd := valStart + attrLen
		if valEnd > end {
			break
		}
		if attrType == stunAttrXorMapped && attrLen >= 8 {
			if addr, ok := decodeMapped(buf[valStart:valEnd], true, txID); ok {
				return addr, nil
			}
		} else if attrType == stunAttrMapped && attrLen >= 8 && fallback == "" {
			if addr, ok := decodeMapped(buf[valStart:valEnd], false, txID); ok {
				fallback = addr
			}
		}
		padded := (attrLen + 3) &^ 3
		off = valStart + padded
	}
	if fallback != "" {
		return fallback, nil
	}
	return "", errors.New("no mapped address in STUN response")
}

func decodeMapped(val []byte, xor bool, txID [12]byte) (string, bool) {
	family := val[1]
	port := binary.BigEndian.Uint16(val[2:4])
	if xor {
		port ^= uint16(stunMagicCookie >> 16)
	}
	switch family {
	case 0x01: // IPv4
		if len(val) < 8 {
			return "", false
		}
		var ip [4]byte
		copy(ip[:], val[4:8])
		if xor {
			var cookie [4]byte
			binary.BigEndian.PutUint32(cookie[:], stunMagicCookie)
			for i := range 4 {
				ip[i] ^= cookie[i]
			}
		}
		return net.JoinHostPort(net.IP(ip[:]).String(), fmt.Sprintf("%d", port)), true
	case 0x02: // IPv6
		if len(val) < 20 {
			return "", false
		}
		var ip [16]byte
		copy(ip[:], val[4:20])
		if xor {
			var mask [16]byte
			binary.BigEndian.PutUint32(mask[0:4], stunMagicCookie)
			copy(mask[4:16], txID[:])
			for i := range 16 {
				ip[i] ^= mask[i]
			}
		}
		return net.JoinHostPort(net.IP(ip[:]).String(), fmt.Sprintf("%d", port)), true
	}
	return "", false
}

func stunProbe(ctx context.Context, pc net.PacketConn, server string) (string, error) {
	addr, err := net.ResolveUDPAddr("udp4", server)
	if err != nil {
		return "", err
	}
	req, txID, err := buildSTUNRequest()
	if err != nil {
		return "", err
	}
	deadline := time.Now().Add(3500 * time.Millisecond)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = pc.SetDeadline(deadline)
	if _, err := pc.WriteTo(req, addr); err != nil {
		return "", err
	}
	buf := make([]byte, 1500)
	for {
		n, _, err := pc.ReadFrom(buf)
		if err != nil {
			return "", err
		}
		if mapped, err := parseSTUNResponse(buf[:n], txID); err == nil {
			return mapped, nil
		}
	}
}

// Format renders a readable STUN diagnostic report.
func (r STUNResult) Format() string {
	var b strings.Builder
	fmt.Fprintf(&b, "NAT Type: %s\n", r.NATType)
	fmt.Fprintf(&b, "Local:    %s\n", r.LocalAddr)
	if r.Mapped1 != "" {
		fmt.Fprintf(&b, "Mapped 1: %s (%s · %d ms)\n", r.Mapped1, r.Server1, r.RTT.Milliseconds())
	}
	if r.Mapped2 != "" {
		fmt.Fprintf(&b, "Mapped 2: %s (%s)\n", r.Mapped2, r.Server2)
	}
	return b.String()
}
