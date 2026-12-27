package main

import (
	"encoding/json"
	"log"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Visitor is a stranger from the internet who was seen at a door.
type Visitor struct {
	IP    string `json:"ip"`
	First int64  `json:"first"`
	Last  int64  `json:"last"`
	Times int    `json:"times"`
	In    bool   `json:"in"` // got a connection, not only a knock
}

// Door is a port on which something listens.
type Door struct {
	Key      string    `json:"key"` // tcp/8181
	Proto    string    `json:"proto"`
	Port     int       `json:"port"`
	Reach    string    `json:"reach"` // in: only the NAS itself, home: the whole home network
	Owner    string    `json:"owner"` // TOS app, empty for the system
	Box      string    `json:"box"`   // address of the container behind it
	BoxPort  int       `json:"boxPort"`
	First    int64     `json:"first"`
	Last     int64     `json:"last"`
	Open     bool      `json:"open"`
	Known    bool      `json:"known"`  // the owner said: this one is fine
	Lasted   bool      `json:"lasted"` // it was open for more than a moment, now or earlier
	Knock    *Knock    `json:"knock"`
	Visitors []Visitor `json:"visitors"`
	told     bool      // the opening is in the log
}

// Entry is one line of the log: opened, closed, street (the router lets
// strangers in), nostreet, visitor.
type Entry struct {
	T    int64  `json:"t"`
	What string `json:"what"`
	Key  string `json:"key"`
	More string `json:"more"`
}

// Settings are the few choices of the owner.
type Settings struct {
	Lang string `json:"lang"`
}

// Test is a running test from outside.
type Test struct {
	Key     string `json:"key"`
	Address string `json:"address"` // public address of the home, empty when not known
	Out     int    `json:"out"`     // port to use from outside
	Until   int64  `json:"until"`
	Visitor string `json:"visitor"` // the stranger who came in
}

// Book remembers all doors.
type Book struct {
	Began int64            `json:"began"`
	Doors map[string]*Door `json:"doors"`
	Log   []Entry          `json:"log"`
	Set   Settings         `json:"settings"`

	mu      sync.Mutex
	dir     string
	home    home
	router  Router
	test    *Test
	dirty   bool
	savedAt int64
	resting func() bool // nobody uses the hard disks at the moment
	knock   func(netip.Addr, int) *Knock
}

const (
	second     = int64(1000)
	minute     = 60 * second
	day        = 24 * 60 * minute
	settled    = minute     // a door counts as opened after this time
	gone       = 5 * minute // and as closed after this one, so that a restart is no news
	keepLog    = 300
	keepGuests = 20
	firstLook  = 10 * minute
)

func openBook(dir string, now int64) *Book {
	b := &Book{Began: now, Doors: map[string]*Door{}, dir: dir, savedAt: now, resting: func() bool { return false }, knock: knock}
	t, err := os.ReadFile(filepath.Join(dir, "book.json"))
	if err == nil && json.Unmarshal(t, b) != nil {
		log.Printf("[WARN] [book] unreadable, starting a new one")
		os.Rename(filepath.Join(dir, "book.json"), filepath.Join(dir, "book.unreadable.json"))
		b.Began, b.Doors, b.Log = now, map[string]*Door{}, nil
	}
	if b.Doors == nil {
		b.Doors = map[string]*Door{}
	}
	for _, d := range b.Doors {
		d.told = true
	}
	return b
}

func (b *Book) note(t int64, what, key, more string) {
	b.Log = append(b.Log, Entry{t, what, key, more})
	if len(b.Log) > keepLog {
		b.Log = b.Log[len(b.Log)-keepLog:]
	}
	b.dirty = true
}

// Look takes one picture of all sockets. It returns the doors that nobody has
// knocked at yet.
func (b *Book) Look(now int64, socks []sock, h home, owners map[int]string, boxes map[string]container) (ask []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.home = h
	seen := map[string]bool{}
	for _, s := range socks {
		if s.Proto == "tcp" && s.State != stListen || s.Proto == "udp" && (s.State != stIdle || !lasting(int(s.Local.Port()))) {
			continue
		}
		k := s.Proto + "/" + strconv.Itoa(int(s.Local.Port()))
		d := b.Doors[k]
		if d == nil {
			d = &Door{Key: k, Proto: s.Proto, Port: int(s.Local.Port()), First: now, Visitors: []Visitor{}}
			b.Doors[k] = d
		}
		reach := h.reach(s.Local.Addr())
		if !seen[k] {
			if !d.Open && d.told {
				// It was closed and is back.
				d.told, d.First = false, now
			}
			d.Open, d.Reach, d.Owner = true, "in", owners[s.UID]
			d.Box, d.BoxPort = boxes[k].IP, boxes[k].Port
			seen[k] = true
		}
		if reach == "home" {
			d.Reach = "home"
		}
		d.Last = now
	}
	for k, d := range b.Doors {
		switch {
		case d.Open && !d.told && now-d.First >= settled:
			d.told, d.Lasted = true, true
			if now-b.Began > firstLook {
				b.note(now, "opened", k, "")
			}
			b.dirty = true
		case !seen[k] && !d.told && !d.Lasted:
			delete(b.Doors, k) // only a short appearance
		case !seen[k] && !d.told:
			d.Open, d.told = false, true
		case !seen[k] && d.Open && now-d.Last >= gone:
			d.Open = false
			b.note(now, "closed", k, "")
		case !d.Open && now-d.Last > 30*day:
			delete(b.Doors, k)
			b.dirty = true
		}
		if n := len(d.Visitors); n > 0 {
			d.Visitors = slices.DeleteFunc(d.Visitors, func(v Visitor) bool { return now-v.Last > 30*day })
			b.dirty = b.dirty || len(d.Visitors) < n
		}
		if d.Open && d.told && d.Proto == "tcp" && (d.Knock == nil || now-d.Knock.At > 7*day) {
			ask = append(ask, k)
		}
	}
	b.guests(now, socks)
	slices.Sort(ask)
	return ask
}

// lasting leaves out the ports that programs use for a moment to ask others.
func lasting(port int) bool { return port < 32768 && port != 68 || port == 41641 || port == 51820 }

// guests notes strangers from the internet who are at one of the doors.
func (b *Book) guests(now int64, socks []sock) {
	for _, s := range socks {
		if s.Proto != "tcp" || s.State == stListen || !b.home.stranger(s.Remote.Addr()) {
			continue
		}
		d := b.Doors["tcp/"+strconv.Itoa(int(s.Local.Port()))]
		if d == nil || !d.Open {
			continue // a connection that the NAS has opened itself
		}
		ip, in := s.Remote.Addr().Unmap().String(), s.State != stKnocking
		if b.test != nil && b.test.Key == d.Key && now < b.test.Until {
			b.test.Visitor = ip
		}
		i := slices.IndexFunc(d.Visitors, func(v Visitor) bool { return v.IP == ip })
		if i < 0 {
			if len(d.Visitors) == 0 {
				b.note(now, "visitor", d.Key, ip)
			}
			d.Visitors = append(d.Visitors, Visitor{IP: ip, First: now})
			if len(d.Visitors) > keepGuests {
				d.Visitors = slices.Delete(d.Visitors, 0, 1)
			}
			i, b.dirty = len(d.Visitors)-1, true
		}
		v := &d.Visitors[i]
		if now-v.Last > 2*minute {
			v.Times++
			b.dirty = true
		}
		v.Last, v.In = now, v.In || in
	}
}

// street gives the doors that the router opens to the internet.
func (b *Book) street(r Router) map[string]int {
	m := map[string]int{}
	for _, x := range r.Maps {
		if ip, err := netip.ParseAddr(x.Client); err == nil && x.On && slices.Contains(b.home.Lan, ip.Unmap()) {
			m[x.Proto+"/"+strconv.Itoa(x.In)] = x.Out
		}
	}
	return m
}

// SetRouter takes over a new answer of the router and logs what has changed.
func (b *Book) SetRouter(now int64, r Router) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if r.Answers && b.router.Answers {
		old, fresh := b.street(b.router), b.street(r)
		for k, out := range fresh {
			if _, had := old[k]; !had {
				b.note(now, "street", k, strconv.Itoa(out))
			}
		}
		for k := range old {
			if _, has := fresh[k]; !has {
				b.note(now, "nostreet", k, "")
			}
		}
	}
	if !r.Answers && b.router.Answers && now-b.router.Asked < 2*60*minute {
		return // one lost answer is no news
	}
	b.router = r
}

// Ask knocks at some doors from inside and keeps the answers.
func (b *Book) Ask(keys []string) {
	for _, k := range keys {
		b.mu.Lock()
		d := b.Doors[k]
		if d == nil || !d.Open {
			b.mu.Unlock()
			continue
		}
		ip, port := netip.MustParseAddr("127.0.0.1"), d.Port
		b.mu.Unlock()
		n := b.knock(ip, port)
		b.mu.Lock()
		if n.Speaks == "" && len(b.home.Lan) > 0 && d.Reach == "home" {
			lan := b.home.Lan[0]
			b.mu.Unlock()
			n = b.knock(lan, port) // some services listen on the network address only
			b.mu.Lock()
		}
		d.Knock, b.dirty = n, true
		b.mu.Unlock()
	}
}

// Save writes the book when something has changed and the disks are awake.
func (b *Book) Save(now int64, must bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.dirty || !must && (now-b.savedAt < 10*minute || b.resting() && now-b.savedAt < day) {
		return
	}
	if err := b.write(); err != nil {
		log.Printf("[ERROR] [book] cannot save: %v", err)
		return
	}
	b.savedAt = now
}

func (b *Book) write() error {
	t, err := json.Marshal(b)
	if err != nil {
		return err
	}
	p := filepath.Join(b.dir, "book.json")
	f, err := os.OpenFile(p+".tmp", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	_, err = f.Write(t)
	if err == nil {
		err = f.Sync() // now, while the disks are awake, and not half a minute later
	}
	if err2 := f.Close(); err == nil {
		err = err2
	}
	if err == nil {
		err = os.Rename(p+".tmp", p)
	}
	if err == nil {
		b.dirty = false
	}
	return err
}

// View is what the page gets.
type View struct {
	Version  string         `json:"version"`
	Now      int64          `json:"now"`
	Began    int64          `json:"began"`
	Doors    []Door         `json:"doors"`
	Router   Router         `json:"router"`
	Home     home           `json:"home"`
	Log      []Entry        `json:"log"`
	Settings Settings       `json:"settings"`
	Test     *Test          `json:"test"`
	Street   map[string]int `json:"street"`
}

func (b *Book) View(now int64) View {
	b.mu.Lock()
	defer b.mu.Unlock()
	v := View{Version: version, Now: now, Began: b.Began, Doors: []Door{}, Router: b.router, Home: b.home, Log: append([]Entry{}, b.Log...), Settings: b.Set, Street: b.street(b.router)}
	if v.Router.Maps == nil {
		v.Router.Maps = []Mapping{}
	}
	v.Home.Lan, v.Home.Global = append([]netip.Addr{}, b.home.Lan...), append([]netip.Addr{}, b.home.Global...)
	for _, d := range b.Doors {
		if d.Open {
			c := *d
			c.Visitors = append([]Visitor{}, d.Visitors...)
			v.Doors = append(v.Doors, c)
		}
	}
	slices.SortFunc(v.Doors, func(a, b Door) int {
		if a.Port != b.Port {
			return a.Port - b.Port
		}
		return strings.Compare(a.Proto, b.Proto)
	})
	if b.test != nil {
		t := *b.test
		v.Test = &t
	}
	return v
}

func (b *Book) SetKnown(key string, known bool) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	d := b.Doors[key]
	if d == nil {
		return false
	}
	d.Known, b.dirty = known, true
	return b.write() == nil
}

func (b *Book) SetSettings(s Settings) error {
	if len(s.Lang) > 5 || strings.Trim(s.Lang, "abcdefghijklmnopqrstuvwxyz-") != "" {
		s.Lang = ""
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.Set = s
	return b.write()
}

const testTime = 2 * minute

// StartTest watches one door closely for two minutes.
func (b *Book) StartTest(now int64, key, address string) *Test {
	b.mu.Lock()
	defer b.mu.Unlock()
	d := b.Doors[key]
	if d == nil || !d.Open {
		return nil
	}
	if address == "" && !b.router.Shared {
		address = b.router.Outside
	}
	out := d.Port
	if o, ok := b.street(b.router)[key]; ok {
		out = o
	}
	b.test = &Test{Key: key, Address: address, Out: out, Until: now + testTime}
	t := *b.test
	return &t
}

func (b *Book) Testing(now int64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.test != nil && now < b.test.Until && b.test.Visitor == ""
}
