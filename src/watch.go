package main

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"
)

// watcher looks at the sockets every few seconds and at the router every half
// hour.
type watcher struct {
	src    sys
	book   *Book
	group  string
	asking sync.Mutex

	home   home
	owners map[int]string
	boxes  map[string]container
	gate   string
	gateMu sync.Mutex

	work    uint64 // sectors read and written by the hard disks so far
	spins   bool
	usedAt  time.Time
	workSet bool
}

const (
	every       = 5 * time.Second
	everyInTest = 300 * time.Millisecond
	askEvery    = 30 * time.Minute
)

func (w *watcher) run(ctx context.Context) {
	jobs := make(chan []string, 1)
	go func() {
		for {
			select {
			case l := <-jobs:
				w.book.Ask(l)
			case <-ctx.Done():
				return
			}
		}
	}()
	var slow, router time.Time
	for {
		now := time.Now()
		if now.Sub(slow) >= 30*time.Second {
			slow = now
			w.home, w.owners, w.boxes = readHome(w.src), w.src.owners(), w.src.containers()
			w.gateMu.Lock()
			w.gate = w.home.Gate
			w.gateMu.Unlock()
		}
		w.disks(now)
		if l := w.book.Look(now.UnixMilli(), w.src.sockets(), w.home, w.owners, w.boxes); len(l) > 0 {
			select {
			case jobs <- l:
			default: // still busy with the last ones
			}
		}
		if now.Sub(router) >= askEvery {
			router = now
			go w.askRouter()
		}
		w.book.Save(now.UnixMilli(), false)
		pause := every
		if w.book.Testing(now.UnixMilli()) {
			pause = everyInTest
		}
		// A test must begin at once, so the long pause is taken in short steps.
		for end := now.Add(pause); time.Now().Before(end); {
			select {
			case <-ctx.Done():
				return
			case <-time.After(min(everyInTest, time.Until(end))):
			}
			if pause == every && w.book.Testing(time.Now().UnixMilli()) {
				break
			}
		}
	}
}

func (w *watcher) askRouter() {
	w.asking.Lock()
	defer w.asking.Unlock()
	w.gateMu.Lock()
	gate := w.gate
	w.gateMu.Unlock()
	w.book.SetRouter(time.Now().UnixMilli(), askRouter(gate, w.group))
}

// disks notices when the hard disks were used, so that the book is written
// only while they are awake.
func (w *watcher) disks(now time.Time) {
	n, spins := parseDiskstats(w.src.read("/proc/diskstats"), func(dev string) bool {
		return strings.TrimSpace(w.src.read("/sys/block/"+dev+"/queue/rotational")) == "1"
	})
	if !w.workSet || n != w.work {
		w.usedAt = now
	}
	w.work, w.spins, w.workSet = n, spins, true
}

func (w *watcher) resting() bool { return w.spins && time.Since(w.usedAt) > 30*time.Second }

func parseDiskstats(text string, spins func(string) bool) (sectors uint64, spinning bool) {
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) < 10 || !strings.HasPrefix(f[2], "sd") || !spins(f[2]) {
			continue // partitions have no entry of their own under /sys/block
		}
		r, _ := strconv.ParseUint(f[5], 10, 64)
		w, _ := strconv.ParseUint(f[9], 10, 64)
		sectors, spinning = sectors+r+w, true
	}
	return
}
