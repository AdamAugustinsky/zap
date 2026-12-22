//go:build !gnui_release

package main

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	wastore "go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"gonativeui/app"
	"gonativeui/ui"
	"gonativeui/widget/script"

	"zapfast/gocore/wa"
	"zapfast/gocore/wa/synth"
	"zapfast/internal/procinfo"
	"zapfast/state"
	"zapfast/ui/screen"
	"zapfast/ui/shell"
)

// -synthetic DIR: the real backend (whatsmeow's engine, SQLCipher, the
// media files) on a made-up account of realistic size, written to DIR the
// first time (gocore/wa/synth): what the demo is too small to show. It
// touches neither the network, the Keychain nor the app's own folders, and
// keeps its settings in memory. -synthetic-session plays a session on it
// offscreen, at 2× and as fast as the frames are ready, and prints a line
// a phase: what it cost, and the footprint after it and at its peak.
type syntheticOptions struct {
	dir, size, profiles, phases string
	session, footprint          bool
}

func (o *syntheticOptions) register(fs *flag.FlagSet) {
	fs.StringVar(&o.dir, "synthetic", "", "open a synthetic account in this folder on the real backend, making it first if it is missing")
	fs.StringVar(&o.size, "synthetic-size", "real", "with -synthetic: the size of an account it makes, real or small")
	fs.BoolVar(&o.session, "synthetic-session", false, "with -synthetic: play the session offscreen, print each phase's cost and footprint, and quit")
	fs.StringVar(&o.phases, "synthetic-phases", "", "with -synthetic-session: only these phases (NAME[,NAME…])")
	fs.StringVar(&o.profiles, "synthetic-profiles", "", "with -synthetic-session: write a CPU profile of each phase, and a heap profile after it, into this folder")
	fs.BoolVar(&o.footprint, "synthetic-footprint", false, "with -synthetic-session: print footprint(1)'s categories at the end")
}

// syntheticAccount is the opener of a synthetic account's core.
type syntheticAccount struct {
	dir    string
	shape  synth.Shape
	client atomic.Pointer[synth.Client]
}

func openSynthetic(o *syntheticOptions) (*syntheticAccount, error) {
	dir, err := filepath.Abs(o.dir)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		size := synth.Real
		if o.size == "small" {
			size = synth.Shape{Seed: 1, Chats: 200, Contacts: 100, Long: 2000, Messages: 4000, Photos: 24, Stickers: 16, Avatars: 100}
		}
		log := func(f string, a ...any) { fmt.Fprintf(os.Stderr, "zapfast: synthetic: "+f+"\n", a...) }
		if err := synth.Generate(dir, size, log); err != nil {
			return nil, err
		}
	}
	y := &syntheticAccount{dir: dir}
	if y.shape, err = synth.Load(dir); err != nil {
		return nil, fmt.Errorf("%s holds no synthetic account: %w", dir, err)
	}
	// A profile picture is asked of WhatsApp again after a day.
	pics, _ := filepath.Glob(filepath.Join(synth.CacheDir(dir), "accounts", "1", "avatars", "*.jpg"))
	now := time.Now()
	for _, p := range pics {
		os.Chtimes(p, now, now)
	}
	return y, nil
}

func (y *syntheticAccount) opener(wake func()) *coreOpener {
	return &coreOpener{
		wake: wake, stateDir: synth.StateDir(y.dir), cacheDir: synth.CacheDir(y.dir), keys: synth.Keys{},
		newClient: func(*wastore.Device) wa.Client {
			c := &synth.Client{Shape: y.shape}
			y.client.Store(c)
			return c
		},
		holdsLock: func() bool { return true },
	}
}

// synthSession is the session: the shell offscreen, the input a script
// gives, and the measurements.
type synthSession struct {
	*shell.Shell
	o   *syntheticOptions
	y   *syntheticAccount
	s   *state.State
	off *app.Offscreen
	p   *script.Player

	frames int
	peak   atomic.Uint64
	stop   chan struct{}
	wg     sync.WaitGroup
}

func (x *synthSession) Script(frame int, in *ui.Input) bool {
	in.Inside, in.Focused = true, true
	if !x.p.Done() && x.p.Err() == nil {
		x.p.Script(frame, in)
	}
	return true
}

func runSyntheticSession(o *syntheticOptions, y *syntheticAccount, s *state.State, sh *shell.Shell) error {
	x := &synthSession{Shell: sh, o: o, y: y, s: s, stop: make(chan struct{})}
	x.p = script.NewPlayer(x, nil, script.Options{})
	sh.Traffic = true
	app.FitCollector() // as app.Run does
	s.Settings.WindowW, s.Settings.WindowH = 1200, 780
	x.sample()
	defer func() { close(x.stop); x.wg.Wait() }()
	fmt.Printf("%-10s %7s %8s %8s %9s %8s %5s %7s | %7s %7s | %6s %6s %6s %6s | %6s %7s\n", "phase", "frames", "wall ms", "cpu ms", "Minstr", "alloc MB", "GCs", "events",
		"MB now", "MB peak", "live", "heap", "free", "stacks", "tex", "decodes")
	cfg := shell.Config(s)
	phases := []struct {
		name string
		f    func() error
	}{
		{"launch", func() error {
			var err error
			if x.off, err = app.NewOffscreen(cfg, 2400, 1560, 2, x); err != nil {
				return err
			}
			x.off.UI.SetSystemAppearance(ui.Appearance{Dark: true, Known: true})
			return x.until("the chat list", func() bool { a := s.Acct(); return a != nil && a.Model.Chats.Loaded() })
		}},
		{"connect", x.connect},
		{"open", func() error { return x.open(0) }},
		{"page", x.page},
		{"start", x.toStart},
		{"newest", x.newest},
		{"list", x.list},
		{"switch", x.switching},
		{"search", x.search},
		{"burst", x.burst},
		{"settle", x.settle},
	}
	defer func() {
		if x.off != nil {
			x.off.Close()
		}
	}()
	for _, p := range phases {
		if o.phases != "" && p.name != "launch" && p.name != "connect" && !strings.Contains(","+o.phases+",", ","+p.name+",") {
			continue
		}
		if err := x.phase(p.name, p.f); err != nil {
			return fmt.Errorf("%s: %w", p.name, err)
		}
		if o.footprint && (p.name == "launch" || p.name == "page") {
			printFootprint()
		}
	}
	if o.footprint {
		printFootprint()
	}
	return nil
}

func printFootprint() {
	out, err := exec.Command("/usr/bin/footprint", "-p", strconv.Itoa(os.Getpid())).CombinedOutput()
	fmt.Printf("%s%v\n", out, err)
}

// sample keeps the footprint's peak (every 5 ms).
func (x *synthSession) sample() {
	x.wg.Add(1)
	go func() {
		defer x.wg.Done()
		t := time.NewTicker(5 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-x.stop:
				return
			case <-t.C:
				if u, ok := procinfo.Read(); ok && u.Footprint > x.peak.Load() {
					x.peak.Store(u.Footprint)
				}
			}
		}
	}()
}

func (x *synthSession) phase(name string, f func() error) error {
	prof := func(string) string { return "" }
	if x.o.profiles != "" {
		prof = func(kind string) string { return filepath.Join(x.o.profiles, name+"."+kind) }
	}
	var m0, m1 runtime.MemStats
	runtime.ReadMemStats(&m0)
	u0, _ := procinfo.Read()
	x.peak.Store(u0.Footprint)
	x.frames = 0
	ev0 := x.events()
	_, d0 := screen.ImageStats()
	stop := startCPUProfile(prof("cpu"))
	t0 := time.Now()
	err := f()
	wall := time.Since(t0)
	stop()
	u1, _ := procinfo.Read()
	runtime.ReadMemStats(&m1)
	tex, d1 := screen.ImageStats()
	mb := func(n uint64) float64 { return float64(n) / (1 << 20) }
	fmt.Printf("%-10s %7d %8.0f %8.0f %9.0f %8.1f %5d %7d | %7.1f %7.1f | %6.1f %6.1f %6.1f %6.1f | %6.1f %7d\n", name, x.frames, float64(wall)/1e6, float64(u1.CPUNs-u0.CPUNs)/1e6,
		float64(u1.Instructions-u0.Instructions)/1e6, mb(m1.TotalAlloc-m0.TotalAlloc), m1.NumGC-m0.NumGC, x.events()-ev0,
		mb(u1.Footprint), mb(max(x.peak.Load(), u1.Footprint)), mb(m1.HeapAlloc), mb(m1.HeapInuse), mb(m1.HeapIdle-m1.HeapReleased), mb(m1.StackInuse), mb(uint64(tex)), d1-d0)
	if p := prof("heap"); p != "" && err == nil {
		writeHeapProfile(p)
	}
	return err
}

func (x *synthSession) events() uint64 {
	if a := x.s.Acct(); a != nil {
		return a.Model.Events()
	}
	return 0
}

func (x *synthSession) frame() {
	x.off.Frame()
	x.frames++
}

// until draws frames until ok, waiting a little for the workers between
// them, as a window waits for its display.
func (x *synthSession) until(what string, ok func() bool) error {
	for give := time.Now().Add(120 * time.Second); !ok(); {
		if time.Now().After(give) {
			return fmt.Errorf("waited too long for %s", what)
		}
		x.frame()
		if !ok() {
			time.Sleep(time.Millisecond)
		}
	}
	x.frame()
	return nil
}

func (x *synthSession) play(steps ...script.Step) error {
	x.p.Load(steps...)
	for !x.p.Done() && x.p.Err() == nil {
		x.frame()
	}
	return x.p.Err()
}

// rest gives the workers d to finish what the frames asked for.
func (x *synthSession) rest(d time.Duration) {
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(8 * time.Millisecond) {
		x.frame()
	}
}

func (x *synthSession) connect() error {
	x.s.StartCores()
	a := x.s.Acct()
	return x.until("the connection and the engine", func() bool { return a.Model.Link.Connected() && a.Conn.(*goConn).eng.Idle() })
}

func (x *synthSession) open(i int) error {
	a := x.s.Acct()
	ref := a.Model.Chats.Find([]byte(synth.Chat(i).String()))
	if ref == 0 {
		return fmt.Errorf("chat %d is not listed", i)
	}
	a.OpenChat(ref)
	return x.until("the chat's messages", func() bool { v := a.Conversation(); return v != nil && v.Len() > 0 && a.Open == ref })
}

// page scrolls up through some 2,000 messages, photos and stickers with
// them, at the pace of a display.
func (x *synthSession) page() error {
	x.rest(300 * time.Millisecond)
	for range 40 {
		if err := x.play(script.Wheel(ui.RoleList, "Messages", 160, 15)); err != nil {
			return err
		}
		x.rest(30 * time.Millisecond)
	}
	return nil
}

// toStart scrolls the long chat to its first message.
func (x *synthSession) toStart() error {
	a := x.s.Acct()
	for v := a.Conversation(); v.Len() < x.y.shape.Long; {
		if err := x.play(script.Wheel(ui.RoleList, "Messages", 20_000, 4)); err != nil {
			return err
		}
	}
	return nil
}

func (x *synthSession) newest() error {
	if err := x.play(script.Click(ui.RoleButton, "Newest message")); err != nil {
		return err
	}
	x.rest(300 * time.Millisecond)
	return nil
}

// list scrolls the chat list down and up.
func (x *synthSession) list() error {
	if err := x.play(script.Wheel(ui.RoleList, "chats", -200, 200)); err != nil {
		return err
	}
	x.rest(100 * time.Millisecond)
	return x.play(script.Wheel(ui.RoleList, "chats", 400, 120))
}

// switching opens 120 chats one after the other.
func (x *synthSession) switching() error {
	for i := 1; i <= 120; i++ {
		if err := x.open(i * 5 % 300); err != nil {
			return err
		}
		for range 4 {
			x.frame()
		}
	}
	return nil
}

// search types words in the list's search, a letter at a time.
func (x *synthSession) search() error {
	a := x.s.Acct()
	if err := x.play(script.Click(ui.RoleSearchField, "Search")); err != nil {
		return err
	}
	for _, w := range []string{"tomorrow", "document dinner", "a"} {
		for _, r := range w {
			if err := x.play(script.Type(string(r))); err != nil {
				return err
			}
			x.rest(60 * time.Millisecond)
		}
		x.rest(400 * time.Millisecond)
		if err := x.until("the engine", func() bool { return a.Conn.(*goConn).eng.Idle() }); err != nil {
			return err
		}
		if err := x.play(script.Key('A', ui.PrimaryMod()), script.Key(ui.KeyBackspace, 0)); err != nil {
			return err
		}
	}
	x.rest(200 * time.Millisecond)
	return nil
}

// burst is 2,000 messages arriving at once in 40 chats, one of them open.
func (x *synthSession) burst() error {
	a, c := x.s.Acct(), x.y.client.Load()
	if err := x.open(4); err != nil {
		return err
	}
	now := time.Now()
	n0 := a.Model.Events()
	for i := range 2000 {
		chat := synth.Chat(i % 40)
		info := types.MessageInfo{MessageSource: types.MessageSource{Chat: chat, Sender: chat}, ID: fmt.Sprintf("3EBURST%08X", i), PushName: "Ada", Timestamp: now.Add(time.Duration(i) * time.Millisecond)}
		if chat.Server == types.GroupServer {
			info.IsGroup, info.Sender = true, synth.Person(i%97)
		}
		c.Emit(&events.Message{Info: info, Message: &waE2E.Message{Conversation: proto.String(synth.Text(i))}})
	}
	return x.until("the burst", func() bool {
		return a.Model.Events() > n0+2000 && a.Conn.(*goConn).eng.Idle() && a.Conn.(*goConn).Pending() == 0
	})
}

// settle leaves the app alone as behind another window: no frames, until what
// the framework gives back at rest (app.FitCollector) and what the graphics
// driver charges for having drawn are gone.
func (x *synthSession) settle() error {
	x.rest(500 * time.Millisecond)
	time.Sleep(10 * time.Second)
	return nil
}
