package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAddresses(t *testing.T) {
	for in, want := range map[string]string{
		"0100007F:1FF5":                         "127.0.0.1:8181",
		"00000000:0016":                         "0.0.0.0:22",
		"00000000000000000000000000000000:01BB": "[::]:443",
		"00000000000000000000000001000000:0277": "[::1]:631",
		"0000000000000000FFFF00000A01A8C0:1F90": "192.168.1.10:8080",
		"B80D0120000000000000000001000000:0050": "[2001:db8::1]:80",
	} {
		if got, ok := parseAddr(in); !ok || got.String() != want {
			t.Errorf("%s: got %v, want %s", in, got, want)
		}
	}
	if _, ok := parseAddr("xyz"); ok {
		t.Error("nonsense was accepted")
	}
}

const tcpText = `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 00000000:1FF5 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 1001 1
   1: 0100007F:0CEA 00000000:0000 0A 00000000:00000000 00:00000000 00000000   999        0 1002 1
   2: 010011AC:2328 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 1003 1
   3: 00000000:1FA0 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1005        0 1004 1
   4: 0A01A8C0:1FF5 097100CB:D431 01 00000000:00000000 00:00000000 00000000     0        0 1005 1
   5: 0A01A8C0:1FF5 1401A8C0:D432 01 00000000:00000000 00:00000000 00000000     0        0 1006 1
   6: 0A01A8C0:9C40 08080808:01BB 01 00000000:00000000 00:00000000 00000000     0        0 1007 1
`

func addrs(s ...string) (out []netip.Addr) {
	for _, x := range s {
		out = append(out, netip.MustParseAddr(x))
	}
	return
}

func testHome() home {
	return home{Gate: "192.168.1.1", Lan: addrs("192.168.1.10"), inner: addrs("172.17.0.1"),
		near: []netip.Prefix{netip.MustParsePrefix("192.168.1.0/24"), netip.MustParsePrefix("2001:db8:0:100::/56")}}
}

func newBook(t *testing.T, now int64) *Book {
	b := openBook(t.TempDir(), now)
	b.knock = func(netip.Addr, int) *Knock { return &Knock{Speaks: "http", Title: "x"} }
	return b
}

func find(v View, key string) *Door {
	for i := range v.Doors {
		if v.Doors[i].Key == key {
			return &v.Doors[i]
		}
	}
	return nil
}

func TestWhoCanReachWhat(t *testing.T) {
	now := int64(1_800_000_000_000)
	b := newBook(t, now)
	b.Look(now, parseSockets(tcpText, "tcp"), testHome(), map[int]string{1005: "jellyfin"}, map[string]container{"tcp/9000": {"172.17.0.5", 9000}})
	v := b.View(now)
	if len(v.Doors) != 4 {
		t.Fatalf("got %d doors: %+v", len(v.Doors), v.Doors)
	}
	for key, want := range map[string]string{"tcp/8181": "home", "tcp/3306": "in", "tcp/9000": "in", "tcp/8096": "home"} {
		if d := find(v, key); d == nil || d.Reach != want {
			t.Errorf("%s: %+v, want %s", key, d, want)
		}
	}
	if find(v, "tcp/8096").Owner != "jellyfin" || find(v, "tcp/9000").Box != "172.17.0.5" {
		t.Error("owner or container is missing")
	}
	g := find(v, "tcp/8181").Visitors
	if len(g) != 1 || g[0].IP != "203.0.113.9" || !g[0].In {
		t.Fatalf("one stranger was there: %+v", g)
	}
	if len(v.Log) != 1 || v.Log[0].What != "visitor" || v.Log[0].More != "203.0.113.9" {
		t.Fatalf("log: %+v", v.Log)
	}
}

func TestNewDoorsAreNews(t *testing.T) {
	now := int64(1_800_000_000_000)
	b := newBook(t, now)
	old, fresh := sock{Proto: "tcp", Local: netip.MustParseAddrPort("0.0.0.0:8181"), State: stListen}, sock{Proto: "tcp", Local: netip.MustParseAddrPort("0.0.0.0:5000"), State: stListen}
	step := func(d time.Duration, s ...sock) []string {
		var l []string
		for end := now + d.Milliseconds(); now < end; now += 5000 {
			l = append(l, b.Look(now, s, testHome(), nil, nil)...)
		}
		return l
	}
	ask := step(20*time.Minute, old)
	if len(ask) == 0 || ask[0] != "tcp/8181" || len(b.Log) != 0 {
		t.Fatalf("doors from the first minutes are no news: %v %+v", ask, b.Log)
	}
	step(30*time.Second, old, fresh)
	step(time.Minute, old)
	if len(b.Log) != 0 || b.Doors["tcp/5000"] != nil {
		t.Fatal("a short appearance is no news")
	}
	step(3*time.Minute, old, fresh)
	step(4*time.Minute, old) // a restart
	step(time.Minute, old, fresh)
	step(6*time.Minute, old)
	if len(b.Log) != 2 || b.Log[0].What != "opened" || b.Log[1].What != "closed" || b.Log[1].Key != "tcp/5000" {
		t.Fatalf("log: %+v", b.Log)
	}
	if find(b.View(now), "tcp/5000") != nil {
		t.Fatal("closed doors are not shown")
	}
}

func TestTheBookSurvivesARestart(t *testing.T) {
	now := int64(1_800_000_000_000)
	b := newBook(t, now)
	s := parseSockets(tcpText, "tcp")
	b.Look(now, s, testHome(), nil, nil)
	b.Look(now+2*minute, s, testHome(), nil, nil)
	b.Ask([]string{"tcp/8181"})
	if !b.SetKnown("tcp/8181", true) || b.SetKnown("tcp/1", true) {
		t.Fatal("only existing doors can be known")
	}
	b.Save(now, true)
	c := openBook(b.dir, now+3*minute)
	c.Look(now+3*minute, s, testHome(), nil, nil)
	d := find(c.View(now), "tcp/8181")
	if d == nil || !d.Known || d.First != now || d.Knock.Title != "x" || len(d.Visitors) != 1 || c.Began != now {
		t.Fatalf("got %+v", d)
	}
	os.WriteFile(filepath.Join(b.dir, "book.json"), []byte("{half"), 0o600)
	if e := openBook(b.dir, 5); e.Began != 5 || len(e.Doors) != 0 {
		t.Fatal("an unreadable book must not stop the app")
	}
}

func TestNothingIsWrittenWhileTheDisksRest(t *testing.T) {
	now := int64(1_800_000_000_000)
	b := newBook(t, now)
	b.resting = func() bool { return true }
	b.dirty = true
	b.Save(now+20*minute, false)
	if _, err := os.Stat(filepath.Join(b.dir, "book.json")); err == nil {
		t.Fatal("woke the disks")
	}
	b.resting = func() bool { return false }
	b.Save(now+20*minute, false)
	if _, err := os.Stat(filepath.Join(b.dir, "book.json")); err != nil {
		t.Fatal(err)
	}
}

// fakeRouter speaks UPnP on this machine.
func fakeRouter(t *testing.T, maps []string, outside string) string {
	t.Helper()
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	mux.HandleFunc("/desc.xml", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<?xml version="1.0"?><root xmlns="urn:schemas-upnp-org:device-1-0"><device><friendlyName>Test Router</friendlyName><deviceList><device><deviceList><device><serviceList><service><serviceType>urn:schemas-upnp-org:service:WANIPConnection:1</serviceType><controlURL>/ctl</controlURL></service></serviceList></device></deviceList></device></deviceList></device></root>`)
	})
	mux.HandleFunc("/ctl", func(w http.ResponseWriter, r *http.Request) {
		b := make([]byte, 4096)
		n, _ := r.Body.Read(b)
		body := string(b[:n])
		if strings.Contains(r.Header.Get("SOAPAction"), "GetExternalIPAddress") {
			fmt.Fprintf(w, `<s:Envelope xmlns:s="x"><s:Body><u:R xmlns:u="y"><NewExternalIPAddress>%s</NewExternalIPAddress></u:R></s:Body></s:Envelope>`, outside)
			return
		}
		for i, m := range maps {
			if strings.Contains(body, fmt.Sprintf("<NewPortMappingIndex>%d<", i)) {
				f := strings.Split(m, ",")
				fmt.Fprintf(w, `<s:Envelope xmlns:s="x"><s:Body><u:R xmlns:u="y"><NewRemoteHost></NewRemoteHost><NewExternalPort>%s</NewExternalPort><NewProtocol>%s</NewProtocol><NewInternalPort>%s</NewInternalPort><NewInternalClient>%s</NewInternalClient><NewEnabled>1</NewEnabled><NewPortMappingDescription>%s</NewPortMappingDescription></u:R></s:Body></s:Envelope>`, f[0], f[1], f[2], f[3], f[4])
				return
			}
		}
		w.WriteHeader(500)
	})
	c, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	go func() {
		b := make([]byte, 2048)
		for {
			n, from, err := c.ReadFrom(b)
			if err != nil {
				return
			}
			if strings.HasPrefix(string(b[:n]), "M-SEARCH") {
				fmt.Fprintf(writer{c, from}, "HTTP/1.1 200 OK\r\nLOCATION: http://198.51.100.7/evil.xml\r\n\r\n")
				fmt.Fprintf(writer{c, from}, "HTTP/1.1 200 OK\r\nLOCATION: %s/desc.xml\r\n\r\n", srv.URL)
			}
		}
	}()
	return c.LocalAddr().String()
}

type writer struct {
	c  net.PacketConn
	to net.Addr
}

func (w writer) Write(b []byte) (int, error) { return w.c.WriteTo(b, w.to) }

func TestTheRouterTellsItsDoors(t *testing.T) {
	group := fakeRouter(t, []string{"18181,TCP,8181,192.168.1.10,TOS", "3074,UDP,3074,192.168.1.50,Game console"}, "203.0.113.77")
	r := askRouter("127.0.0.1", group)
	if !r.Answers || r.Name != "Test Router" || r.Outside != "203.0.113.77" || r.Shared || len(r.Maps) != 2 {
		t.Fatalf("got %+v", r)
	}
	if m := r.Maps[0]; m.Proto != "tcp" || m.Out != 18181 || m.In != 8181 || m.Client != "192.168.1.10" || m.Name != "TOS" || !m.On {
		t.Fatalf("got %+v", m)
	}
	now := int64(1_800_000_000_000)
	b := newBook(t, now)
	b.Look(now, parseSockets(tcpText, "tcp"), testHome(), nil, nil)
	b.SetRouter(now, Router{Asked: now, Answers: true})
	r.Asked = now
	b.SetRouter(now, r)
	v := b.View(now)
	if len(v.Street) != 1 || v.Street["tcp/8181"] != 18181 || v.Log[len(v.Log)-1].What != "street" {
		t.Fatalf("got %+v %+v", v.Street, v.Log)
	}
	b.SetRouter(now+minute, Router{Asked: now + minute})
	if !b.View(now).Router.Answers {
		t.Fatal("one lost answer is no news")
	}
	if x := b.StartTest(now, "tcp/8181", ""); x == nil || x.Address != "203.0.113.77" || x.Out != 18181 {
		t.Fatalf("got %+v", x)
	}
	b.Look(now+second, parseSockets(tcpText, "tcp"), testHome(), nil, nil)
	if x := b.View(now).Test; x.Visitor != "203.0.113.9" || b.Testing(now) {
		t.Fatalf("got %+v", x)
	}
}

func TestAnAddressSharedByTheProvider(t *testing.T) {
	r := askRouter("127.0.0.1", fakeRouter(t, nil, "100.72.1.4"))
	if !r.Answers || !r.Shared || r.Outside != "100.72.1.4" {
		t.Fatalf("got %+v", r)
	}
	if r := askRouter("127.0.0.1", "127.0.0.1:9"); r.Answers {
		t.Fatal("nobody was there")
	}
}

func TestKnocking(t *testing.T) {
	page := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<html><title>\n My &amp; Media  Server </title>")
	})
	plain, secret := httptest.NewServer(page), httptest.NewUnstartedServer(page)
	secret.TLS = &tls.Config{}
	secret.StartTLS()
	defer plain.Close()
	defer secret.Close()
	talk := func(text string) net.Listener {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { l.Close() })
		go func() {
			for {
				c, err := l.Accept()
				if err != nil {
					return
				}
				c.Write([]byte(text))
				c.Close()
			}
		}()
		return l
	}
	port := func(a net.Addr) int { return a.(*net.TCPAddr).Port }
	home := netip.MustParseAddr("127.0.0.1")
	if k := knock(home, port(plain.Listener.Addr())); k.Speaks != "http" || k.Secret || k.Title != "My & Media Server" {
		t.Errorf("web page: %+v", k)
	}
	if k := knock(home, port(secret.Listener.Addr())); k.Speaks != "http" || !k.Secret || k.Title != "My & Media Server" || k.Until == 0 {
		t.Errorf("encrypted page: %+v", k)
	}
	if k := knock(home, port(talk("SSH-2.0-OpenSSH_9.2\r\n").Addr())); k.Speaks != "ssh" || !k.Secret {
		t.Errorf("ssh: %+v", k)
	}
	if k := knock(home, port(talk("220 Welcome to the FTP service\r\n").Addr())); k.Speaks != "ftp" || k.Secret {
		t.Errorf("ftp: %+v", k)
	}
	if k := knock(home, 1); k.Speaks != "" {
		t.Errorf("closed: %+v", k)
	}
}

func TestPublicAddress(t *testing.T) {
	c, _ := net.ListenPacket("udp4", "127.0.0.1:0")
	defer c.Close()
	go func() {
		b := make([]byte, 512)
		n, from, _ := c.ReadFrom(b)
		a := append(b[:n:n], 0xC0, 12, 0, 16, 0, 3, 0, 0, 0, 0, 0, 13, 12)
		a[2], a[7] = 0x80, 1
		c.WriteTo(append(a, "203.0.113.77"...), from)
	}()
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	if ip, err := outsideAddress(ctx, c.LocalAddr().String()); err != nil || ip != "203.0.113.77" {
		t.Fatalf("got %q, %v", ip, err)
	}
	if _, err := parseWhoami([]byte("short"), 20); err == nil {
		t.Fatal("nonsense was accepted")
	}
}

func TestStrangers(t *testing.T) {
	h := testHome()
	for ip, want := range map[string]bool{"203.0.113.9": true, "192.168.1.77": false, "10.8.0.2": false, "100.100.1.1": false, "127.0.0.1": false, "2001:db8:0:1ff::5": false, "2001:db8:5::5": true, "fe80::1": false, "fd00::1": false, "::ffff:8.8.8.8": true} {
		if h.stranger(netip.MustParseAddr(ip)) != want {
			t.Errorf("%s: want %v", ip, want)
		}
	}
	if g := gateway("Iface Destination Gateway Flags RefCnt Use Metric Mask MTU Window IRTT\neth0 00000000 0101A8C0 0003 0 0 100 00000000 0 0 0"); g != "192.168.1.1" {
		t.Errorf("gateway: %q", g)
	}
}

func TestContainersAndOwners(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "proc/77"), 0o755)
	os.WriteFile(filepath.Join(root, "proc/77/cmdline"), []byte("/usr/bin/docker-proxy\x00-proto\x00tcp\x00-host-ip\x000.0.0.0\x00-host-port\x009000\x00-container-ip\x00172.17.0.5\x00-container-port\x0080\x00"), 0o644)
	if m := (sys{root}).containers(); m["tcp/9000"] != (container{"172.17.0.5", 80}) {
		t.Fatalf("got %+v", m)
	}
	os.MkdirAll(filepath.Join(root, "usr/local/jellyfin"), 0o755)
	os.Chown(filepath.Join(root, "usr/local/jellyfin"), 1005, 1005)
	if os.Geteuid() == 0 && (sys{root}).owners()[1005] != "jellyfin" {
		t.Fatal("owner")
	}
}

func TestLoginIsNeeded(t *testing.T) {
	now := time.Now().UnixMilli()
	b := newBook(t, now)
	b.Look(now, parseSockets(tcpText, "tcp"), testHome(), nil, nil)
	s := &Server{book: b, ask: func() {}, outside: func(context.Context) (string, error) { return "203.0.113.77", nil }}
	do := func(method, url, body, cookie, token string) (int, View) {
		r := httptest.NewRequest(method, url, strings.NewReader(body))
		r.Header.Set("Cookie", cookie)
		r.Header.Set("X-Csrf-Token", token)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		var v View
		json.Unmarshal(w.Body.Bytes(), &v)
		return w.Code, v
	}
	if c, _ := do("GET", "/v2/proxy/open-doors/state", "", "TMSESSNAME=s", ""); c != 401 {
		t.Fatalf("got %d", c)
	}
	in := "TMSESSNAME=s; X-Csrf-Token=t"
	if c, v := do("GET", "/v2/proxy/open-doors/state", "", in, "t"); c != 200 || len(v.Doors) != 4 {
		t.Fatalf("got %d %+v", c, v)
	}
	if c, v := do("POST", "/test", `{"key":"tcp/8181"}`, in, "t"); c != 200 || v.Test == nil || v.Test.Address != "203.0.113.77" || v.Test.Out != 8181 {
		t.Fatalf("got %d %+v", c, v.Test)
	}
	if c, _ := do("POST", "/test", `{"key":"tcp/1"}`, in, "t"); c != 404 {
		t.Fatalf("got %d", c)
	}
	if c, v := do("PUT", "/settings", `{"lang":"zh-cn"}`, in, "t"); c != 200 || v.Settings.Lang != "zh-cn" {
		t.Fatalf("got %d %+v", c, v.Settings)
	}
}
