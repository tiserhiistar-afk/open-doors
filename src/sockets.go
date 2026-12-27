package main

import (
	"encoding/hex"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// sys reads what the kernel tells everybody. Nothing here needs special rights.
type sys struct{ root string }

func (s sys) read(p string) string {
	b, err := os.ReadFile(filepath.Join(s.root, p))
	if err != nil {
		return ""
	}
	return string(b)
}

// sock is one line of /proc/net/tcp and its relatives.
type sock struct {
	Proto         string // tcp or udp
	Local, Remote netip.AddrPort
	State         byte
	UID           int
}

const (
	stEstablished = 0x01
	stKnocking    = 0x03 // somebody asks to come in
	stIdle        = 0x07 // an open udp port looks like this
	stListen      = 0x0A
)

// parseAddr reads the kernel's way of writing an address: each group of four
// bytes is turned around.
func parseAddr(s string) (netip.AddrPort, bool) {
	a, p, ok := strings.Cut(s, ":")
	b, err := hex.DecodeString(a)
	port, err2 := strconv.ParseUint(p, 16, 16)
	if !ok || err != nil || err2 != nil || (len(b) != 4 && len(b) != 16) {
		return netip.AddrPort{}, false
	}
	for i := 0; i < len(b); i += 4 {
		b[i], b[i+1], b[i+2], b[i+3] = b[i+3], b[i+2], b[i+1], b[i]
	}
	ip, _ := netip.AddrFromSlice(b)
	return netip.AddrPortFrom(ip.Unmap(), uint16(port)), true
}

func parseSockets(text, proto string) (out []sock) {
	for i, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if i == 0 || len(f) < 8 {
			continue
		}
		l, ok1 := parseAddr(f[1])
		r, ok2 := parseAddr(f[2])
		st, err := strconv.ParseUint(f[3], 16, 8)
		uid, err2 := strconv.Atoi(f[7])
		if !ok1 || !ok2 || err != nil || err2 != nil {
			continue
		}
		out = append(out, sock{proto, l, r, byte(st), uid})
	}
	return
}

func (s sys) sockets() (all []sock) {
	for _, n := range []string{"tcp", "tcp6", "udp", "udp6"} {
		all = append(all, parseSockets(s.read("/proc/net/"+n), n[:3])...)
	}
	return
}

// home is what the NAS knows about its own place in the network.
type home struct {
	Gate   string         `json:"gate"`
	Lan    []netip.Addr   `json:"lan"`    // addresses in the home network
	Global []netip.Addr   `json:"global"` // addresses that are valid in the whole IPv6 internet
	inner  []netip.Addr   // addresses that only containers can reach
	near   []netip.Prefix // everything in here is a neighbour
}

func virtual(dev string) bool {
	for _, p := range []string{"docker", "br-", "veth", "virbr", "lxc", "lxd", "cni"} {
		if strings.HasPrefix(dev, p) {
			return true
		}
	}
	return false
}

func readHome(s sys) home {
	h := home{Gate: gateway(s.read("/proc/net/route"))}
	list, _ := net.Interfaces()
	for _, dev := range list {
		addrs, _ := dev.Addrs()
		for _, a := range addrs {
			p, err := netip.ParsePrefix(a.String())
			if err != nil || p.Addr().IsLoopback() || p.Addr().IsLinkLocalUnicast() {
				continue
			}
			ip := p.Addr().Unmap()
			switch {
			case virtual(dev.Name):
				h.inner = append(h.inner, ip)
			case ip.Is6() && public(ip):
				h.Global = append(h.Global, ip)
				near, _ := ip.Prefix(56) // providers give a home a /56 or less
				h.near = append(h.near, near)
			default:
				h.Lan = append(h.Lan, ip)
			}
			h.near = append(h.near, p.Masked())
		}
	}
	return h
}

// gateway finds the router in the text of /proc/net/route.
func gateway(text string) string {
	best, metric := "", uint64(1<<63)
	for i, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if i == 0 || len(f) < 8 || f[1] != "00000000" || f[2] == "00000000" {
			continue
		}
		a, ok := parseAddr(f[2] + ":0")
		if m, _ := strconv.ParseUint(f[6], 10, 64); ok && m < metric {
			best, metric = a.Addr().String(), m
		}
	}
	return best
}

var shared = netip.MustParsePrefix("100.64.0.0/10") // providers and VPNs use it, nobody else sees it

// public tells whether an address belongs to the open internet.
func public(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !shared.Contains(ip)
}

// stranger tells whether an address is outside this home.
func (h home) stranger(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !public(ip) {
		return false
	}
	for _, p := range h.near {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

// reach tells who can use a door that is bound to this address.
func (h home) reach(ip netip.Addr) string {
	if ip.IsLoopback() {
		return "in"
	}
	for _, x := range h.inner {
		if x == ip {
			return "in"
		}
	}
	return "home"
}

// owners knows which TOS app belongs to which system user: every app folder
// below /usr/local belongs to the user of its app.
func (s sys) owners() map[int]string {
	m := map[int]string{}
	list, _ := os.ReadDir(filepath.Join(s.root, "/usr/local"))
	for _, e := range list {
		fi, err := os.Stat(filepath.Join(s.root, "/usr/local", e.Name()))
		if err != nil || !fi.IsDir() {
			continue
		}
		if st, ok := fi.Sys().(*syscall.Stat_t); ok && st.Uid != 0 {
			m[int(st.Uid)] = e.Name()
		}
	}
	return m
}

// container is the other end of a published container port.
type container struct {
	IP   string
	Port int
}

// containers reads the command lines of Docker's port helpers. Each one says
// which port of the NAS leads to which container.
func (s sys) containers() map[string]container {
	m := map[string]container{}
	list, _ := os.ReadDir(filepath.Join(s.root, "/proc"))
	for _, e := range list {
		if e.Name()[0] < '1' || e.Name()[0] > '9' {
			continue
		}
		c := s.read("/proc/" + e.Name() + "/cmdline")
		if !strings.Contains(c, "docker-proxy") {
			continue
		}
		v := map[string]string{}
		a := strings.Split(c, "\x00")
		for i := 1; i+1 < len(a); i++ {
			if strings.HasPrefix(a[i], "-") {
				v[strings.TrimLeft(a[i], "-")] = a[i+1]
			}
		}
		p, _ := strconv.Atoi(v["container-port"])
		if v["proto"] != "" && v["host-port"] != "" {
			m[v["proto"]+"/"+v["host-port"]] = container{v["container-ip"], p}
		}
	}
	return m
}
