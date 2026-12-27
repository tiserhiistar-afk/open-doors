// A home router for the tests: it answers the search for UPnP routers and
// lists the port forwards from a file, one per line:
//
//	outside port,protocol,inside port,device,name
//
// Usage: router <own address> <file> <outside address>
package main

import (
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
)

const service = "urn:schemas-upnp-org:service:WANIPConnection:1"

func envelope(w io.Writer, action, body string) {
	fmt.Fprintf(w, `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:%sResponse xmlns:u="%s">%s</u:%sResponse></s:Body></s:Envelope>`, action, service, body, action)
}

func main() {
	own, file, outside := os.Args[1], os.Args[2], os.Args[3]
	index := regexp.MustCompile(`<NewPortMappingIndex>(\d+)<`)
	http.HandleFunc("/desc.xml", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `<?xml version="1.0"?><root xmlns="urn:schemas-upnp-org:device-1-0"><device><deviceType>urn:schemas-upnp-org:device:InternetGatewayDevice:1</deviceType><friendlyName>Attic Router</friendlyName><deviceList><device><deviceList><device><serviceList><service><serviceType>%s</serviceType><controlURL>/ctl</controlURL></service></serviceList></device></deviceList></device></deviceList></device></root>`, service)
	})
	http.HandleFunc("/ctl", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		action := r.Header.Get("SOAPAction")
		log.Print(action)
		switch {
		case strings.Contains(action, "GetExternalIPAddress"):
			envelope(w, "GetExternalIPAddress", "<NewExternalIPAddress>"+outside+"</NewExternalIPAddress>")
			return
		case strings.Contains(action, "GetGenericPortMappingEntry"):
			text, _ := os.ReadFile(file)
			lines := strings.Fields(strings.ReplaceAll(string(text), " ", "_"))
			if m := index.FindSubmatch(b); m != nil {
				if i, _ := strconv.Atoi(string(m[1])); i < len(lines) {
					f := strings.Split(lines[i], ",")
					envelope(w, "GetGenericPortMappingEntry", fmt.Sprintf("<NewRemoteHost></NewRemoteHost><NewExternalPort>%s</NewExternalPort><NewProtocol>%s</NewProtocol><NewInternalPort>%s</NewInternalPort><NewInternalClient>%s</NewInternalClient><NewEnabled>1</NewEnabled><NewPortMappingDescription>%s</NewPortMappingDescription><NewLeaseDuration>0</NewLeaseDuration>", f[0], f[1], f[2], f[3], strings.ReplaceAll(f[4], "_", " ")))
					return
				}
			}
		}
		w.WriteHeader(http.StatusInternalServerError)
		io.WriteString(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><s:Fault><detail><UPnPError><errorCode>713</errorCode></UPnPError></detail></s:Fault></s:Body></s:Envelope>`)
	})
	go func() {
		group := &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 1900}
		c, err := net.ListenMulticastUDP("udp4", nil, group)
		if err != nil {
			log.Fatal(err)
		}
		b := make([]byte, 2048)
		for {
			n, from, err := c.ReadFromUDP(b)
			if err != nil {
				log.Fatal(err)
			}
			if strings.HasPrefix(string(b[:n]), "M-SEARCH") && strings.Contains(string(b[:n]), "InternetGatewayDevice:1") {
				fmt.Fprintf(to{c, from}, "HTTP/1.1 200 OK\r\nCACHE-CONTROL: max-age=120\r\nST: urn:schemas-upnp-org:device:InternetGatewayDevice:1\r\nLOCATION: http://%s:5000/desc.xml\r\nEXT:\r\n\r\n", own)
			}
		}
	}()
	log.Fatal(http.ListenAndServe(":5000", nil))
}

type to struct {
	c *net.UDPConn
	a *net.UDPAddr
}

func (t to) Write(b []byte) (int, error) { return t.c.WriteToUDP(b, t.a) }
