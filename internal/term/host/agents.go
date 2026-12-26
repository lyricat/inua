package host

import (
	"cmp"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lyricat/inua/internal/i18n"
	"github.com/lyricat/inua/internal/term/agent"
	"github.com/lyricat/inua/internal/term/vt"
)

// The host follows each pane's agent (section 9) and shell commands: which
// program runs, from the PTY's foreground process (checked every second)
// and the shell's OSC 133 marks, and an agent's state, from the screen
// after output (at most a few times a second). A blocked or finished
// agent, or a long shell command finishing, in a pane nobody looks at
// posts a notification.

// checkEvery is how often the panes' foreground processes are looked at.
const checkEvery = time.Second

// screenDelay is how long after output a pane's screen is read.
const screenDelay = 300 * time.Millisecond

// longCommand is how long a shell command runs before finishing in a pane
// nobody looks at posts a notification.
var longCommand = 10 * time.Second

// paneCmd is a non-agent command running in a pane, or finished while
// nobody looked at it.
type paneCmd struct {
	running bool
	osc     bool      // started by OSC 133;C; ends on 133;D or 133;A
	done    bool      // finished unseen, until the pane is seen
	text    string    // the command shown
	since   time.Time // when running began, or when it finished
	exit    int       // exit status when known
}

// oscStatusEntry is one active OSC 7501 status record on a pane.
type oscStatusEntry struct {
	state agent.State
	app   string
	title string
	msg   string
	seq   uint64
}

// paneAgent is a pane's agent and what the host knows of its program.
type paneAgent struct {
	title    string          // the title the agent reported
	fg       int             // the foreground process group last seen
	command  string          // the command running, "" while the shell waits
	detected *agent.Manifest // the manifest checkProcess matched by process
	m        *agent.Manifest
	t        agent.Tracker
	cmd      paneCmd
	timer    *time.Timer               // a screen read waiting
	osc7501  map[string]oscStatusEntry // active OSC 7501 records by id ("" for root)
	oscSeq   uint64
}

// follow starts watching the panes' programs; it ends with the host.
func (h *Host) follow() {
	tick := time.NewTicker(checkEvery)
	defer tick.Stop()
	for {
		select {
		case <-h.done:
			return
		case <-tick.C:
			changed := false
			var notes []note
			for _, p := range h.allPanes() {
				ch, n := h.checkProcess(p)
				changed = ch || changed
				if n != nil {
					notes = append(notes, *n)
				}
			}
			if changed {
				h.publish()
			}
			for _, n := range notes {
				h.notify(n)
			}
		}
	}
}

func (h *Host) allPanes() []*pane {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]*pane, 0, len(h.panes))
	for _, p := range h.panes {
		out = append(out, p)
	}
	return out
}

// atShell says the pane's own process (its shell) is in the foreground.
// p.mu is held.
func (p *pane) atShell() bool {
	if p.pty == nil || p.exited {
		return false
	}
	fg, err := p.pty.Foreground()
	return err == nil && fg == p.pty.Pid()
}

// endAgent clears a pane's agent once its process has ended. p.mu is held.
func (p *pane) endAgent() bool {
	a := &p.agent
	if a.m == nil && !a.t.Reported && len(a.osc7501) == 0 {
		return false
	}
	if a.timer != nil {
		a.timer.Stop()
		a.timer = nil
	}
	a.m, a.detected, a.t, a.title, a.cmd, a.osc7501 = nil, nil, agent.Tracker{}, "", paneCmd{}, nil
	return true
}

// checkProcess looks at a pane's foreground process: a new one may be an
// agent or a shell command, or end one. It reports whether what the
// columns show changed, and any notification to post.
func (h *Host) checkProcess(p *pane) (bool, *note) {
	h.mu.Lock()
	forget := h.forget
	h.mu.Unlock()

	p.mu.Lock()
	defer p.mu.Unlock()
	a := &p.agent
	if p.exited {
		if a.m != nil && a.t.State != agent.Exited {
			return a.t.Set(agent.Exited, "", time.Now()), nil
		}
		return false, nil
	}
	fg, err := p.pty.Foreground()
	if err != nil || fg == a.fg {
		return false, nil
	}
	wasFirst := a.fg == 0
	a.fg = fg
	var argv []string
	override := ""
	if fg != p.pty.Pid() {
		argv = procArgs(fg)
		override = procEnv(fg, "INUA_TERM_AGENT")
	}
	a.command = cleanCmd(strings.Join(argv, " "), forget)
	var m *agent.Manifest
	if h.Agents != nil {
		m = h.Agents.Detect(argv, override)
	}
	a.detected = m
	if fg == p.pty.Pid() {
		p.resume7577 = nil
	}
	now := time.Now()
	switch {
	case m == nil && a.m == nil && !a.t.Reported:
		if fg != p.pty.Pid() {
			return p.cmdStart(a.command, false, forget, now) || !wasFirst, nil
		}
		if wasFirst {
			return false, nil
		}
		if !a.cmd.osc {
			ch, n := h.cmdEnd(p, 0, false, now)
			return ch || true, n
		}
		return true, nil
	case m == nil && a.t.Reported && fg != p.pty.Pid():
		a.cmd = paneCmd{}
		return true, nil // one that reports itself, run by something not known
	case m == nil:
		// The agent ended: the pane is a shell (or a plain command) again.
		p.endAgent()
		if fg != p.pty.Pid() {
			p.cmdStart(a.command, false, forget, now)
		}
		return true, nil
	case a.m == nil || a.m.Type != m.Type:
		if len(a.osc7501) > 0 {
			// Upgrade a generic OSC 7501 manifest to the known agent's
			// icon and colour without losing the state it already reported.
			if a.m == nil || a.m.Icon == "" {
				a.m, a.t.Type = m, m.Type
			}
			a.cmd = paneCmd{}
			return true, nil
		}
		a.m, a.title, a.cmd = m, "", paneCmd{}
		a.t = agent.Tracker{Type: m.Type, State: agent.Idle, Since: now}
		h.readScreenLater(p)
		return true, nil
	}
	a.cmd = paneCmd{}
	return true, nil
}

// cmdStart records a non-agent command running in p. p.mu is held.
func (p *pane) cmdStart(raw string, osc bool, forget []string, now time.Time) bool {
	a := &p.agent
	if p.exited || a.m != nil || a.t.Reported {
		return false
	}
	text := cleanCmd(raw, forget)
	if a.cmd.running {
		changed := false
		if osc && !a.cmd.osc {
			a.cmd.osc = true
		}
		if text != "" && (a.cmd.text == "" || osc) && text != a.cmd.text {
			a.cmd.text = text
			changed = true
		}
		return changed
	}
	a.cmd = paneCmd{running: true, osc: osc, text: text, since: now}
	return true
}

// cmdEnd finishes a non-agent command in p: unseen, it stays done until
// seen, and a command that ran for longCommand posts a notification. p.mu
// is held.
func (h *Host) cmdEnd(p *pane, exit int, hasExit bool, now time.Time) (bool, *note) {
	a := &p.agent
	c := &a.cmd
	if !c.running {
		if c.done && hasExit && exit != 0 && c.exit == 0 {
			c.exit = exit
			return true, nil
		}
		return false, nil
	}
	ran := now.Sub(c.since)
	h.mu.Lock()
	forget := h.forget
	h.mu.Unlock()
	name := cmp.Or(c.text, a.command, cleanCmd(p.lastRun, forget))
	a.command = ""
	if a.m != nil || a.t.Reported || h.looking(p.id) {
		*c = paneCmd{}
		return true, nil
	}
	code := 0
	if hasExit {
		code = exit
	}
	*c = paneCmd{done: true, text: name, since: now, exit: code}
	if ran >= longCommand {
		return true, cmdNote(p.id, name, p.folder(), code)
	}
	return true, nil
}

// cleanCmd is a command line for titles and notifications: on one line,
// an absolute program path shortened to its base name, and secret
// arguments matching forget stripped to the program name alone.
func cleanCmd(raw string, forget []string) string {
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return ""
	}
	if strings.HasPrefix(fields[0], "/") {
		fields[0] = filepath.Base(fields[0])
	}
	if forgotten(raw, forget) {
		return fields[0]
	}
	s := strings.Join(fields, " ")
	if r := []rune(s); len(r) > 80 {
		return string(r[:79]) + "…"
	}
	return s
}

func cmdNote(pane int, cmd, dir string, exit int) *note {
	if cmd == "" {
		cmd = i18n.T("Command")
	}
	summary := i18n.Tf("%s is done", cmd)
	if exit != 0 {
		summary = i18n.Tf("%s failed (exit %d)", cmd, exit)
	}
	return &note{pane: pane, summary: summary, body: shortHome(dir)}
}

func shortHome(dir string) string {
	if dir == "" {
		return ""
	}
	if home, err := os.UserHomeDir(); err == nil {
		if dir == home {
			return "~"
		}
		if rel, ok := strings.CutPrefix(dir, home+string(filepath.Separator)); ok {
			return "~/" + rel
		}
	}
	return dir
}

// readScreenLater reads a pane's screen for its agent's state a moment
// from now, once for any output until then. p.mu is held.
func (h *Host) readScreenLater(p *pane) {
	a := &p.agent
	if a.m == nil || a.timer != nil || len(a.osc7501) > 0 || (a.t.Reported && len(a.m.States) == 0) {
		return
	}
	var timer *time.Timer
	timer = time.AfterFunc(screenDelay, func() {
		p.mu.Lock()
		if p.agent.timer != timer {
			p.mu.Unlock()
			return
		}
		p.agent.timer = nil
		changed, note := h.readScreen(p)
		p.mu.Unlock()
		if changed {
			h.publish()
		}
		if note != nil {
			h.notify(*note)
		}
	})
	a.timer = timer
}

// readScreen sets a pane's agent's state from its screen and title.
// p.mu is held; a notification to post comes back.
func (h *Host) readScreen(p *pane) (bool, *note) {
	a := &p.agent
	if a.m == nil || p.term == nil || p.exited {
		return false, nil
	}
	if a.fg != 0 && a.fg != p.pty.Pid() && p.atShell() {
		a.fg = p.pty.Pid()
		a.command = ""
		p.resume7577 = nil
		return p.endAgent(), nil
	}
	if len(a.osc7501) > 0 {
		return false, nil
	}
	state, ask := a.m.State(p.term.Tail(p.rows))
	if a.t.Reported && state == "" {
		// An agent that reports says what it does; its screen adds what
		// its reports leave out (Claude Code's hooks say nothing of a
		// question it asks), and a question gone was answered.
		if a.t.State != agent.Blocked {
			return false, nil
		}
		state = agent.Working
	}
	if state == "" {
		state = agent.Idle
		if _, spinning := agent.Title(p.title); spinning && strings.ContainsFunc(p.title, func(r rune) bool { return r >= 0x2800 && r <= 0x28ff }) {
			state = agent.Working // a braille spinner in the title
		}
	}
	before := a.t.State
	if !a.t.Set(state, ask, time.Now()) {
		return false, nil
	}
	if (a.t.State == agent.Blocked || a.t.State == agent.Done) && before != a.t.State && !h.looking(p.id) {
		return true, agentNote(p.id, a.m.Name, a.t.State, p.title, ask)
	}
	return true, nil
}

// agentNote is the notification for an agent that needs you, failed or is done.
func agentNote(pane int, name string, s agent.State, title, ask string) *note {
	n := &note{pane: pane, summary: i18n.Tf("%s needs you", name), body: ask}
	switch s {
	case agent.Done:
		n.summary, n.body = i18n.Tf("%s is done", name), ask
	case agent.Error:
		n.summary, n.body = i18n.Tf("%s failed", name), ask
	}
	if n.body == "" {
		n.body, _ = agent.Title(title)
	}
	return n
}

// scanOSC handles OSC 7501 (Program Status Protocol) and OSC 7577
// (Program Resume Protocol) sequences in raw PTY output. p.mu is held.
func (p *pane) scanOSC(b []byte) (publish bool, notes []note, resumeChanged, markUsed bool) {
	now := time.Now()
	p.osc.feed(b, func(code int, body string) {
		switch code {
		case oscCodeStatus:
			r, ok := parseOSC7501(body)
			if !ok {
				return
			}
			ch, n := p.host.applyOSC7501(p, r, now)
			publish = publish || ch
			if n != nil {
				notes = append(notes, *n)
			}
		case oscCodeResume:
			ch, reg := p.applyOSC7577(body, now)
			resumeChanged = resumeChanged || ch
			markUsed = markUsed || reg
		}
	})
	return publish, notes, resumeChanged, markUsed
}

// applyOSC7501 applies one validated OSC 7501 report to p. p.mu is held.
func (h *Host) applyOSC7501(p *pane, r osc7501Report, now time.Time) (bool, *note) {
	if r.Query {
		if !p.exited {
			select {
			case p.answers <- osc7501QueryReply:
			default:
			}
		}
		return false, nil
	}
	a := &p.agent
	if r.Clear {
		if len(a.osc7501) == 0 {
			if r.ID == "" && a.t.Reported {
				if a.detected != nil && !p.atShell() {
					a.m, a.title = a.detected, ""
					a.t = agent.Tracker{Type: a.detected.Type, State: agent.Idle, Since: now}
					return true, nil
				}
				return p.endAgent(), nil
			}
			return false, nil
		}
		if r.ID == "" {
			clear(a.osc7501)
		} else {
			delete(a.osc7501, r.ID)
			pre := r.ID + "/"
			for k := range a.osc7501 {
				if strings.HasPrefix(k, pre) {
					delete(a.osc7501, k)
				}
			}
		}
		if len(a.osc7501) == 0 {
			if a.detected != nil && !p.atShell() {
				a.m, a.title = a.detected, ""
				a.t = agent.Tracker{Type: a.detected.Type, State: agent.Idle, Since: now}
				return true, nil
			}
			return p.endAgent(), nil
		}
	} else {
		if a.osc7501 == nil {
			a.osc7501 = map[string]oscStatusEntry{}
		}
		a.oscSeq++
		a.osc7501[r.ID] = oscStatusEntry{
			state: r.State,
			app:   r.App,
			title: r.Title,
			msg:   r.Msg,
			seq:   a.oscSeq,
		}
	}

	// Roll up active records: blocked > error > working > done > idle,
	// breaking ties in favour of the latest update.
	var best oscStatusEntry
	for _, e := range a.osc7501 {
		if oscStatePriority(e.state) > oscStatePriority(best.state) ||
			(oscStatePriority(e.state) == oscStatePriority(best.state) && e.seq > best.seq) {
			best = e
		}
	}
	root := a.osc7501[""]
	app := cmp.Or(root.app, best.app)
	title := cmp.Or(root.title, best.title)
	var appSeq, titleSeq uint64
	for _, e := range a.osc7501 {
		if app == "" && e.app != "" && e.seq > appSeq {
			app, appSeq = e.app, e.seq
		}
		if title == "" && e.title != "" && e.seq > titleSeq {
			title, titleSeq = e.title, e.seq
		}
	}

	mf := h.manifestForOSC(p, app)
	changed := a.m == nil || a.m.Type != mf.Type || a.m.Name != mf.Name
	if a.m == nil || a.m.Type != mf.Type {
		a.t = agent.Tracker{Type: mf.Type, State: agent.Idle, Since: now, Reported: true}
	}
	a.m = mf
	a.t.Reported = true
	a.cmd = paneCmd{}
	if a.timer != nil {
		a.timer.Stop()
		a.timer = nil
	}
	if a.title != title {
		a.title = title
		changed = true
	}
	before := a.t.State
	if a.t.Set(best.state, best.msg, now) {
		changed = true
	}
	var n *note
	if a.t.State != before && (a.t.State == agent.Blocked || a.t.State == agent.Done || a.t.State == agent.Error) && !h.looking(p.id) {
		n = agentNote(p.id, a.m.Name, a.t.State, cmp.Or(a.title, p.title), best.msg)
	}
	return changed, n
}

func oscStatePriority(s agent.State) int {
	switch s {
	case agent.Blocked:
		return 5
	case agent.Error:
		return 4
	case agent.Working:
		return 3
	case agent.Done:
		return 2
	case agent.Idle:
		return 1
	}
	return 0
}

// manifestForOSC resolves the manifest for an OSC 7501 report on p. p.mu is held.
func (h *Host) manifestForOSC(p *pane, app string) *agent.Manifest {
	if app != "" {
		if h.Agents != nil {
			if m := h.Agents.ByApp(app); m != nil {
				return m
			}
		}
		return &agent.Manifest{Type: app, Name: app}
	}
	if p.agent.detected != nil {
		return p.agent.detected
	}
	if p.pty != nil && !p.exited {
		if fg, err := p.pty.Foreground(); err == nil && fg > 0 && fg != p.pty.Pid() {
			argv := procArgs(fg)
			override := procEnv(fg, "INUA_TERM_AGENT")
			if h.Agents != nil {
				if m := h.Agents.Detect(argv, override); m != nil {
					p.agent.detected = m
					return m
				}
			}
			if len(argv) > 0 {
				name := filepath.Base(argv[0])
				if name != "" {
					return &agent.Manifest{Type: name, Name: name}
				}
			}
		}
	}
	if p.agent.m != nil {
		return p.agent.m
	}
	if fields := strings.Fields(p.lastRun); len(fields) > 0 {
		if h.Agents != nil {
			if m := h.Agents.Detect(fields, ""); m != nil {
				return m
			}
		}
		name := filepath.Base(fields[0])
		if name != "" {
			return &agent.Manifest{Type: name, Name: name}
		}
	}
	return &agent.Manifest{Type: "program", Name: i18n.T("Command")}
}

// programNotes takes the notifications a pane's program sent (OSC 9,
// 777): they go on to the desktop when nobody looks at the pane, and an
// agent's may say its state (Claude Code's "needs your permission", "is
// waiting for your input"). p.mu is held.
func (h *Host) programNotes(p *pane, ns []vt.Notification) {
	a := &p.agent
	changed := false
	for _, n := range ns {
		low := strings.ToLower(n.Title + " " + n.Body)
		if a.m != nil && !a.t.Reported {
			// A state the agent's own notification will tell of.
			var s agent.State
			switch {
			case strings.Contains(low, "permission") || strings.Contains(low, "needs your") || strings.Contains(low, "approval required"):
				s = agent.Blocked
			case strings.Contains(low, "waiting for your input") || strings.Contains(low, "turn complete"):
				s = agent.Idle
			}
			if s != "" {
				before := a.t.State
				if a.t.Set(s, n.Body, time.Now()) {
					changed = true
					if a.t.State != before && (a.t.State == agent.Blocked || a.t.State == agent.Done) {
						nn, id := agentNote(p.id, a.m.Name, a.t.State, p.title, a.t.Ask), p.id
						go func() {
							if !h.looking(id) {
								h.notify(*nn)
							}
						}()
					}
				}
				continue
			}
		}
		summary := n.Title
		if summary == "" {
			summary = p.title
			if a.m != nil {
				summary = a.m.Name
			}
		}
		id := p.id
		go func() {
			if !h.looking(id) {
				h.notify(note{pane: id, summary: summary, body: n.Body})
			}
		}()
	}
	if changed {
		go h.publish()
	}
}

// report is an agent saying what it does, through its hooks or
// `inua-term report`: its screen is not read for state after that. Only
// a process running in the pane (from, the reporter, whose controlling
// terminal is the pane's) may: Codex runs its notify from a daemon that
// left the pane it started in and keeps that pane's INUA_TERM_PANE, so
// the turns of every Codex anywhere came to that pane.
func (h *Host) report(m Message, from int) error {
	p := h.pane(m.Pane)
	if p == nil {
		return fmt.Errorf("no pane %d", m.Pane)
	}
	if from <= 0 || !p.pty.Controls(from) {
		return fmt.Errorf("pane %d: the reporter does not run in it", m.Pane)
	}
	s := agent.State(m.AgentState)
	switch s {
	case agent.Working, agent.Blocked, agent.Done, agent.Error, agent.Idle, "":
	default:
		return fmt.Errorf("state %q: want working, blocked, done, error or idle", s)
	}
	p.mu.Lock()
	a := &p.agent
	if m.Agent != "" && (a.m == nil || a.m.Type != m.Agent) {
		mf := &agent.Manifest{Type: m.Agent, Name: m.Agent}
		if h.Agents != nil {
			if known := h.Agents.ByType(m.Agent); known != nil {
				mf = known
			}
		}
		a.m, a.t = mf, agent.Tracker{Type: mf.Type, State: agent.Idle, Since: time.Now()}
	}
	if a.m == nil {
		p.mu.Unlock()
		return errors.New("no agent in the pane: name it with --agent")
	}
	a.t.Reported, a.cmd = true, paneCmd{}
	if m.Title != "" {
		a.title = m.Title
	}
	var n *note
	if s != "" {
		before := a.t.State
		if s == agent.Done {
			a.t.Set(agent.Working, "", time.Now()) // done is the end of a turn
		}
		a.t.Set(s, m.Summary, time.Now())
		if a.t.State != before && (a.t.State == agent.Blocked || a.t.State == agent.Done || a.t.State == agent.Error) && !h.looking(p.id) {
			n = agentNote(p.id, a.m.Name, a.t.State, p.title, m.Summary)
			if a.title != "" {
				n.body = a.title
				if (a.t.State == agent.Blocked || a.t.State == agent.Error) && m.Summary != "" {
					n.body = m.Summary
				}
			}
		}
	}
	p.mu.Unlock()
	h.publish()
	if n != nil {
		h.notify(*n)
	}
	return nil
}

// seen is the user looking at a pane: a done agent or command there is
// idle again.
func (h *Host) seen(id int) {
	p := h.pane(id)
	if p == nil {
		return
	}
	p.mu.Lock()
	changed := p.agent.t.Seen(time.Now())
	if p.agent.cmd.done {
		p.agent.cmd = paneCmd{}
		changed = true
	}
	p.mu.Unlock()
	if changed {
		h.publish()
	}
}

// looking says a window is active and shows the pane with the focus.
func (h *Host) looking(id int) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	active := false
	for c := range h.clients {
		active = active || c.active
	}
	s, _ := h.m.Session(h.m.Shown.Session)
	return active && s != nil && s.Focus == id
}

// note is a notification about a pane.
type note struct {
	pane          int
	summary, body string
}

// Desktop is what the host asks of the desktop it runs on
// (internal/term/desktop).
type Desktop interface {
	// Notify posts a notification; show runs when its Show is taken.
	Notify(summary, body string, show func()) error
	// Raise brings inua-term's window up: the one open, else a new one.
	Raise()
}

func (h *Host) notify(n note) {
	if !h.Notify || h.Desktop == nil {
		return
	}
	if err := h.Desktop.Notify(n.summary, n.body, func() { h.showPane(n.pane) }); err != nil {
		log.Printf("host: notify: %v", err)
	}
}

// showPane shows a pane's session with the pane focused, and brings a
// window up.
func (h *Host) showPane(id int) {
	h.mu.Lock()
	s, w := h.m.PaneSession(id)
	if s != nil {
		h.m.Show(w.ID, s.ID)
		s.Focus = id
	}
	h.mu.Unlock()
	if s == nil {
		return
	}
	h.publish()
	h.seen(id)
	if h.Desktop != nil {
		h.Desktop.Raise()
	}
}
