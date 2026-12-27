package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Mapping is a door in the router: whoever knocks at Out from the internet is
// led to port In of the device Client.
type Mapping struct {
	Proto  string `json:"proto"`
	Out    int    `json:"out"`
	In     int    `json:"in"`
	Client string `json:"client"`
	Name   string `json:"name"`
	On     bool   `json:"on"`
}

// Router is what the router told about its doors.
type Router struct {
	Asked   int64     `json:"asked"`
	Answers bool      `json:"answers"` // it speaks UPnP
	Name    string    `json:"name"`
	Outside string    `json:"outside"` // its address in the internet
	Shared  bool      `json:"shared"`  // that address is not a public one
	Maps    []Mapping `json:"maps"`
}

const searchText = "M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 2\r\nST: %s\r\n\r\n"

// findRouter asks the home network for a router and takes only the answer of
// the real one, the default gateway.
func findRouter(ctx context.Context, gate string, group string) (string, error) {
	c, err := net.ListenPacket("udp4", ":0")
	if err != nil {
		return "", err
	}
	defer c.Close()
	for _, to := range []string{group, net.JoinHostPort(gate, "1900")} {
		a, err := net.ResolveUDPAddr("udp4", to)
		if err != nil {
			continue
		}
		for _, st := range []string{"urn:schemas-upnp-org:device:InternetGatewayDevice:1", "urn:schemas-upnp-org:device:InternetGatewayDevice:2"} {
			c.WriteTo(fmt.Appendf(nil, searchText, st), a)
		}
	}
	end, _ := ctx.Deadline()
	c.SetReadDeadline(end)
	b := make([]byte, 4096)
	for {
		n, from, err := c.ReadFrom(b)
		if err != nil {
			return "", err
		}
		if host, _, _ := net.SplitHostPort(from.String()); host != gate {
			continue
		}
		r, err := http.ReadResponse(bufio.NewReader(bytes.NewReader(b[:n])), nil)
		if err != nil {
			continue
		}
		u, err := url.Parse(r.Header.Get("Location"))
		if err != nil || u.Scheme != "http" || u.Hostname() != gate {
			continue // never follow an address to somewhere else
		}
		return u.String(), nil
	}
}

type upnpDevice struct {
	Name     string        `xml:"friendlyName"`
	Services []upnpService `xml:"serviceList>service"`
	Devices  []upnpDevice  `xml:"deviceList>device"`
}

type upnpService struct {
	Type    string `xml:"serviceType"`
	Control string `xml:"controlURL"`
}

func (d upnpDevice) wan() (upnpService, bool) {
	for _, s := range d.Services {
		if strings.Contains(s.Type, ":WANIPConnection:") || strings.Contains(s.Type, ":WANPPPConnection:") {
			return s, true
		}
	}
	for _, x := range d.Devices {
		if s, ok := x.wan(); ok {
			return s, true
		}
	}
	return upnpService{}, false
}

var toRouter = &http.Client{
	Timeout:       4 * time.Second,
	Transport:     &http.Transport{Proxy: nil, DisableKeepAlives: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func fetch(ctx context.Context, method, u, action string, body string) ([]byte, error) {
	r, err := http.NewRequestWithContext(ctx, method, u, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	if action != "" {
		r.Header["SOAPACTION"] = []string{`"` + action + `"`}
		r.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	}
	a, err := toRouter.Do(r)
	if err != nil {
		return nil, err
	}
	defer a.Body.Close()
	b, err := io.ReadAll(io.LimitReader(a.Body, 512<<10))
	if err == nil && a.StatusCode != http.StatusOK {
		err = errors.New(a.Status)
	}
	return b, err
}

// leaves collects the texts of all innermost elements.
func leaves(b []byte) map[string]string {
	m, d, last := map[string]string{}, xml.NewDecoder(bytes.NewReader(b)), ""
	var text strings.Builder
	for {
		t, err := d.Token()
		if err != nil {
			return m
		}
		switch t := t.(type) {
		case xml.StartElement:
			last = t.Name.Local
			text.Reset()
		case xml.CharData:
			text.Write(t)
		case xml.EndElement:
			if t.Name.Local == last {
				m[last] = strings.TrimSpace(text.String())
			}
			last = ""
		}
	}
}

func soap(ctx context.Context, u, service, action, args string) (map[string]string, error) {
	b, err := fetch(ctx, "POST", u, service+"#"+action, `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body><u:`+action+` xmlns:u="`+service+`">`+args+`</u:`+action+`></s:Body></s:Envelope>`)
	return leaves(b), err
}

const maxMappings = 256

// askRouter reads the list of doors that programs have opened in the router.
// It never changes anything there.
func askRouter(gate, group string) Router {
	out := Router{Asked: time.Now().UnixMilli(), Maps: []Mapping{}}
	if gate == "" {
		return out
	}
	ctx, stop := context.WithTimeout(context.Background(), 3500*time.Millisecond)
	defer stop()
	where, err := findRouter(ctx, gate, group)
	if err != nil {
		return out
	}
	ctx, stop2 := context.WithTimeout(context.Background(), 40*time.Second)
	defer stop2()
	b, err := fetch(ctx, "GET", where, "", "")
	if err != nil {
		return out
	}
	var doc struct {
		Base   string     `xml:"URLBase"`
		Device upnpDevice `xml:"device"`
	}
	if xml.Unmarshal(b, &doc) != nil {
		return out
	}
	s, ok := doc.Device.wan()
	base, _ := url.Parse(where)
	if x, err := url.Parse(doc.Base); err == nil && x.Hostname() == gate {
		base = x
	}
	ctl, err := base.Parse(s.Control)
	if !ok || err != nil || ctl.Hostname() != gate || ctl.Scheme != "http" || strings.ContainsAny(s.Type, `<>"&`) {
		return out
	}
	out.Answers, out.Name = true, clip(doc.Device.Name, 60)
	if r, err := soap(ctx, ctl.String(), s.Type, "GetExternalIPAddress", ""); err == nil {
		if ip, err := netip.ParseAddr(r["NewExternalIPAddress"]); err == nil && !ip.IsUnspecified() {
			out.Outside, out.Shared = ip.String(), !public(ip)
		}
	}
	seen := map[string]bool{}
	for i := 0; i < maxMappings; i++ {
		r, err := soap(ctx, ctl.String(), s.Type, "GetGenericPortMappingEntry", "<NewPortMappingIndex>"+strconv.Itoa(i)+"</NewPortMappingIndex>")
		if err != nil || r["NewInternalClient"] == "" {
			break
		}
		o, _ := strconv.Atoi(r["NewExternalPort"])
		in, _ := strconv.Atoi(r["NewInternalPort"])
		m := Mapping{strings.ToLower(clip(r["NewProtocol"], 3)), o, in, clip(r["NewInternalClient"], 45), clip(r["NewPortMappingDescription"], 60), r["NewEnabled"] != "0"}
		k := fmt.Sprint(m.Proto, m.Out, m.Client)
		if seen[k] {
			break // some routers repeat the last entry for ever
		}
		seen[k] = true
		out.Maps = append(out.Maps, m)
	}
	return out
}

func clip(s string, n int) string {
	r := []rune(strings.Join(strings.Fields(strings.Map(func(c rune) rune {
		if c < 32 || c == 127 {
			return ' '
		}
		return c
	}, s)), " "))
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}
