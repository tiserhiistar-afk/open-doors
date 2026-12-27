package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"html"
	"io"
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Knock is what a door says when the NAS itself knocks at it.
type Knock struct {
	At     int64  `json:"at"`
	Speaks string `json:"speaks"` // http, ssh, ftp, other or nothing
	Secret bool   `json:"secret"` // encrypted
	Title  string `json:"title"`  // of the web page
	Hello  string `json:"hello"`  // first line of a talkative service
	Until  int64  `json:"until"`  // end of the certificate
}

// Printers print whatever is sent to these ports.
func silentPort(p int) bool { return p == 515 || p == 631 || (p >= 9100 && p <= 9107) }

var titleTag = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

const patience = 1500 * time.Millisecond

func knock(ip netip.Addr, port int) *Knock {
	k := &Knock{At: time.Now().UnixMilli()}
	if silentPort(port) {
		return k
	}
	to := net.JoinHostPort(ip.String(), strconv.Itoa(port))
	d := net.Dialer{Timeout: patience}
	c, err := d.Dial("tcp", to)
	if err != nil {
		return k
	}
	c.SetDeadline(time.Now().Add(patience))
	b := make([]byte, 256)
	n, _ := c.Read(b)
	c.Close()
	if n > 0 {
		k.Speaks = "other"
		if line, _, _ := strings.Cut(string(b[:n]), "\n"); printable(line) {
			k.Hello = clip(line, 80)
			switch {
			case strings.HasPrefix(line, "SSH-"):
				k.Speaks, k.Secret = "ssh", true
			case strings.HasPrefix(line, "220") && strings.Contains(strings.ToLower(line), "ftp"):
				k.Speaks = "ftp"
			}
		}
		return k
	}
	if s, err := tls.DialWithDialer(&d, "tcp", to, &tls.Config{InsecureSkipVerify: true, ServerName: "localhost"}); err == nil {
		k.Secret, k.Speaks = true, "other"
		if l := s.ConnectionState().PeerCertificates; len(l) > 0 {
			k.Until = l[0].NotAfter.UnixMilli()
		}
		askPage(s, k)
		s.Close()
		return k
	}
	if c, err := d.Dial("tcp", to); err == nil {
		askPage(c, k)
		c.Close()
	}
	return k
}

func printable(s string) bool {
	for _, c := range strings.TrimSpace(s) {
		if c < 32 || c == 0xFFFD {
			return false
		}
	}
	return strings.TrimSpace(s) != ""
}

func askPage(c net.Conn, k *Knock) {
	c.SetDeadline(time.Now().Add(2 * patience))
	io.WriteString(c, "GET / HTTP/1.1\r\nHost: localhost\r\nUser-Agent: open-doors\r\nAccept: text/html\r\nConnection: close\r\n\r\n")
	b, _ := io.ReadAll(io.LimitReader(bufio.NewReader(c), 64<<10))
	if !strings.HasPrefix(string(b), "HTTP/") {
		return
	}
	k.Speaks = "http"
	if m := titleTag.FindSubmatch(b); m != nil {
		k.Title = clip(html.UnescapeString(string(m[1])), 60)
	}
}

// outsideAddress asks Cloudflare's name server who is asking. This happens only
// when somebody starts a test from outside.
func outsideAddress(ctx context.Context, server string) (string, error) {
	q := []byte{0x4f, 0x44, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0}
	for _, part := range []string{"whoami", "cloudflare"} {
		q = append(append(q, byte(len(part))), part...)
	}
	q = append(q, 0, 0, 16, 0, 3) // TXT in the class CHAOS
	var d net.Dialer
	c, err := d.DialContext(ctx, "udp4", server)
	if err != nil {
		return "", err
	}
	defer c.Close()
	b := make([]byte, 1024)
	for range 3 {
		c.Write(q)
		c.SetReadDeadline(time.Now().Add(patience))
		n, err := c.Read(b)
		if err != nil {
			continue
		}
		return parseWhoami(b[:n], len(q))
	}
	return "", errors.New("no answer")
}

func parseWhoami(b []byte, question int) (string, error) {
	bad := errors.New("unreadable answer")
	if len(b) < question+13 || binary.BigEndian.Uint16(b[6:]) == 0 {
		return "", bad
	}
	// The name of the answer is a pointer of two bytes, then type, class, time and length.
	r := b[question:]
	n := int(binary.BigEndian.Uint16(r[10:]))
	if r[0]&0xC0 != 0xC0 || n < 2 || len(r) < 12+n || int(r[12]) > n-1 {
		return "", bad
	}
	ip, err := netip.ParseAddr(string(r[13 : 13+int(r[12])]))
	if err != nil {
		return "", bad
	}
	return ip.String(), nil
}
