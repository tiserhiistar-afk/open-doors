// Open Doors shows which ports of a TerraMaster NAS are open, who can reach
// them and which of them lead to the internet. It changes nothing.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

var version = "dev"

type stamped struct{ w io.Writer }

func (s stamped) Write(b []byte) (int, error) {
	_, err := fmt.Fprintf(s.w, "[%s] %s", time.Now().Format("2006-01-02 15:04:05"), b)
	return len(b), err
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func listen(sock, dev string) (net.Listener, error) {
	if dev != "" {
		return net.Listen("tcp", dev)
	}
	if err := os.MkdirAll(filepath.Dir(sock), 0o755); err != nil {
		return nil, err
	}
	if err := os.Remove(sock); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	l, err := net.Listen("unix", sock)
	if err != nil {
		return nil, err
	}
	return l, os.Chmod(sock, 0o660)
}

func main() {
	show := flag.Bool("version", false, "print the version and stop")
	dev := flag.String("dev", "", "development: listen on this TCP address without the TOS login")
	web := flag.String("web", "", "development: folder with the page")
	quiet := flag.Bool("quiet", false, "development: do not knock at the doors")
	group := flag.String("group", "239.255.255.250:1900", "development: where to look for the router")
	root := flag.String("root", "/", "development: folder with a copy of /proc and /sys")
	flag.Parse()
	if *show {
		fmt.Println(version)
		return
	}
	log.SetFlags(0)
	log.SetOutput(stamped{os.Stdout})
	if os.Geteuid() == 0 && *dev == "" {
		log.Fatal("[ERROR] [main] refusing to run as root")
	}

	src := sys{*root}
	dir := env("OPEN_DOORS_DATA", "/usr/local/open-doors/data")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		log.Fatalf("[ERROR] [main] cannot open the data folder: %v", err)
	}
	book := openBook(dir, time.Now().UnixMilli())
	if *quiet {
		book.knock = func(netip.Addr, int) *Knock { return &Knock{At: time.Now().UnixMilli()} }
	}
	w := &watcher{src: src, book: book, group: *group}
	book.resting = w.resting
	srv := &Server{book: book, ask: w.askRouter, open: *dev != "", web: *web,
		outside: func(ctx context.Context) (string, error) { return outsideAddress(ctx, "1.1.1.1:53") }}

	l, err := listen(env("OPEN_DOORS_SOCKET", "/var/api/open-doors.sock"), *dev)
	if err != nil {
		log.Fatalf("[ERROR] [main] cannot listen: %v", err)
	}
	hs := &http.Server{Handler: srv, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, ErrorLog: log.Default()}
	go func() {
		if err := hs.Serve(l); !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("[ERROR] [main] server stopped: %v", err)
		}
	}()
	log.Printf("[INFO] [main] Open Doors %s is watching", version)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	w.run(ctx)

	book.Save(time.Now().UnixMilli(), true)
	end, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	hs.Shutdown(end)
	log.Print("[INFO] [main] stopped")
}
