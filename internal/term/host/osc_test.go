package host

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lyricat/inua/internal/term/agent"
	"github.com/lyricat/inua/internal/term/shellint"
	"github.com/lyricat/inua/internal/term/vt"
)

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

func TestOSCScannerChunksAndUTF8(t *testing.T) {
	stream := "安静\r\n" +
		"\x1b]2;window title\x07" +
		"\x1b]7501;?\x1b\\" +
		"output between\n" +
		"\x1b]7501;state=working:app=claude-code\x07" +
		"\x1b]7501;aborted\x18" +
		"\x1b]7577;pid=1:time=2:clear=1:mac=aa\x1b\\" +
		"日本語テスト"

	type item struct {
		code int
		body string
	}
	want := []item{
		{7501, "?"},
		{7501, "state=working:app=claude-code"},
		{7577, "pid=1:time=2:clear=1:mac=aa"},
	}

	// Feed 1 byte at a time, 3 bytes at a time, and whole.
	for _, step := range []int{1, 2, 3, 7, len(stream)} {
		var s oscScanner
		var got []item
		b := []byte(stream)
		for i := 0; i < len(b); i += step {
			s.feed(b[i:min(i+step, len(b))], func(code int, body string) {
				got = append(got, item{code, body})
			})
		}
		if !slices.Equal(got, want) {
			t.Errorf("step %d: got %+v, want %+v", step, got, want)
		}
	}
}

func TestParseOSC7501(t *testing.T) {
	if r, ok := parseOSC7501("?"); !ok || !r.Query {
		t.Fatalf("query: %+v %v", r, ok)
	}
	msg := b64("Apply 3 to add, 1 to change, 0 to destroy?")
	title := strings.TrimRight(b64("Deploy staging"), "=") // unpadded base64
	r, ok := parseOSC7501("state=blocked:kind=permission:app=terraform:id=plan/apply:progress=40:title=" + title + ":msg=" + msg + ":unknown_future=1")
	if !ok {
		t.Fatal("valid blocked report rejected")
	}
	if r.State != agent.Blocked || r.Kind != "permission" || r.App != "terraform" || r.ID != "plan/apply" ||
		!r.HasProgress || r.Progress != 40 || r.Title != "Deploy staging" || r.Msg != "Apply 3 to add, 1 to change, 0 to destroy?" {
		t.Errorf("parsed %+v", r)
	}

	if r, ok := parseOSC7501("state=clear:id=plan/apply"); !ok || !r.Clear || r.ID != "plan/apply" {
		t.Errorf("clear: %+v %v", r, ok)
	}
	if r, ok := parseOSC7501("state=error:app=cargo:msg=" + b64("2 tests failed")); !ok || r.State != agent.Error || r.Msg != "2 tests failed" {
		t.Errorf("error: %+v %v", r, ok)
	}
	// Bidi override characters are stripped from decoded text.
	if r, ok := parseOSC7501("state=working:title=" + b64("safe\u202etext")); !ok || r.Title != "safetext" {
		t.Errorf("bidi strip: %+v %v", r, ok)
	}

	for _, bad := range []string{
		"",
		"app=claude-code",                                      // missing state
		"state=sleeping",                                       // unknown state
		"state=working:kind=permission",                        // kind without blocked
		"state=done:progress=50",                               // progress on done
		"state=working:progress=101",                           // progress > 100
		"state=working:progress=-1",                            // negative progress
		"state=working:id=/leading",                            // empty id segment
		"state=working:id=a/b/c/d/e/f/g/h/i",                   // > 8 levels
		"state=working:app=bad/slash",                          // invalid app char
		"state=working:msg=***not-base64***",                   // bad base64
		"state=working:msg=" + b64("line1\nline2"),             // control char in msg
		"state=working:title=" + b64(strings.Repeat("a", 193)), // title > 192 bytes
		"state=working:BADKEY=1",                               // uppercase key
	} {
		if r, ok := parseOSC7501(bad); ok {
			t.Errorf("parseOSC7501(%q) = %+v, want discard", bad, r)
		}
	}
}

func TestParseOSC7577(t *testing.T) {
	now := time.Unix(1_798_000_000, 0)
	tok := "secret-pane-token-1234567890"
	sign := func(body string, secret string) string {
		return body + ":mac=" + osc7577MAC(body, secret)
	}

	argv := strings.Join([]string{b64("claude"), b64("--resume"), strings.TrimRight(b64("sess-42"), "=")}, ",")
	cwd := b64("/home/me/project")
	body := fmt.Sprintf("pid=4321:time=%d:argv=%s:cwd=%s:need=cwd", now.Unix()-5, argv, cwd)
	r, disp := parseOSC7577(sign(body, tok), tok, now)
	if disp != osc7577Accept {
		t.Fatalf("valid report disposition = %v", disp)
	}
	if r.PID != 4321 || !slices.Equal(r.Argv, []string{"claude", "--resume", "sess-42"}) || r.CWD != "/home/me/project" || r.Clear {
		t.Errorf("parsed %+v", r)
	}

	// clear=1 report.
	clearBody := fmt.Sprintf("pid=4321:time=%d:clear=1", now.Unix())
	if r, disp := parseOSC7577(sign(clearBody, tok), tok, now); disp != osc7577Accept || !r.Clear || r.PID != 4321 {
		t.Errorf("clear: %+v %v", r, disp)
	}

	// Ignored: wrong token, missing mac, trailing field after mac, expired timestamp.
	for _, ignored := range []string{
		sign(body, "wrong-token"),
		body,
		sign(body, tok) + ":extra=1",
		sign(fmt.Sprintf("pid=4321:time=%d:clear=1", now.Unix()-120), tok),
		sign(fmt.Sprintf("pid=0:time=%d:clear=1", now.Unix()), tok),
	} {
		if _, disp := parseOSC7577(ignored, tok, now); disp != osc7577Ignore {
			t.Errorf("parseOSC7577(%q) = %v, want ignore", ignored, disp)
		}
	}

	// Rejected (authenticated, valid pid+time, structural violation): caller purges pid's record.
	for _, badBody := range []string{
		fmt.Sprintf("pid=4321:time=%d", now.Unix()),                                         // neither argv nor clear
		fmt.Sprintf("pid=4321:time=%d:clear=1:argv=%s", now.Unix(), b64("claude")),          // both argv and clear
		fmt.Sprintf("pid=4321:time=%d:clear=0", now.Unix()),                                 // clear != 1
		fmt.Sprintf("pid=4321:time=%d:clear=1:cwd=%s", now.Unix(), cwd),                     // clear with cwd
		fmt.Sprintf("pid=4321:time=%d:argv=,%s", now.Unix(), b64("--resume")),               // empty first argv element
		fmt.Sprintf("pid=4321:time=%d:argv=%s", now.Unix(), b64("bad\narg")),                // control char in argv
		fmt.Sprintf("pid=4321:time=%d:argv=%s:cwd=%s", now.Unix(), b64("nvim"), b64("rel")), // relative cwd
		fmt.Sprintf("pid=4321:time=%d:argv=%s:need=unknown_cap", now.Unix(), b64("nvim")),   // unsupported need
	} {
		r, disp := parseOSC7577(sign(badBody, tok), tok, now)
		if disp != osc7577Reject || r.PID != 4321 {
			t.Errorf("parseOSC7577(%q) = (%+v, %v), want reject for pid 4321", badBody, r, disp)
		}
	}
}

// End-to-end OSC 7501: capability query (? → 7501;?), app mapping
// (claude-code → claude), hierarchical sub-task rollup and partial clear,
// non-agent tool error notifications, seen reset, and full clear.
func TestOSC7501EndToEnd(t *testing.T) {
	if err := vt.Load(); err != nil {
		t.Skip(err)
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash")
	}
	home := t.TempDir()
	os.WriteFile(filepath.Join(home, ".bashrc"), []byte("PS1='$ '\n"), 0o600)
	t.Setenv("HOME", home)
	t.Setenv("SHELL", bash)
	shellDir := t.TempDir()
	if err := shellint.Install(shellDir); err != nil {
		t.Fatal(err)
	}

	h, path := startHost(t)
	h.ExitWhenEmpty = false
	h.ShellDir = shellDir
	h.Agents, _ = agent.Load("")
	h.Notify = true
	desk := &fakeDesktop{raised: make(chan struct{}, 1)}
	h.Desktop = desk

	w := newWatcher()
	c := dial(t, path, w)
	c.SetActive(true)
	ws, err := c.Open(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	st, _ := c.State()
	firstSess := st.Model.Workspaces[0].Sessions[0].ID
	id := st.Model.Workspaces[0].Sessions[0].Focus
	c.Attach(id)

	// Probe ESC ] 7501 ; ? ST on a standalone pane and verify the reply.
	probeScript := `stty raw -echo; printf '\033]7501;?\033\\'; head -c 10 | od -An -c; stty sane`
	probeID, err := c.Create([]string{"sh", "-c", probeScript}, "", nil, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	c.Attach(probeID)
	w.waitFor(t, "7501 query reply", func() bool {
		return strings.Contains(strings.Join(strings.Fields(w.text(probeID)), ""), `033]7501;?033\`)
	})

	// Switch view to a second session so notifications fire for unseen id.
	otherSess, err := c.NewSession(ws, "")
	if err != nil {
		t.Fatal(err)
	}

	pane := func() PaneInfo {
		st, _ := c.State()
		for _, p := range st.Panes {
			if p.ID == id {
				return p
			}
		}
		return PaneInfo{}
	}
	wait := func(what string, ok func(PaneInfo) bool) PaneInfo {
		t.Helper()
		deadline := time.Now().Add(6 * time.Second)
		for {
			p := pane()
			if ok(p) {
				return p
			}
			if time.Now().After(deadline) {
				t.Fatalf("waiting for %s: %+v", what, p)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}

	w.waitFor(t, "first prompt", func() bool { return strings.Contains(w.text(id), "$ ") })

	// Helper child process reading OSC 7501 payloads line by line.
	driver := filepath.Join(t.TempDir(), "osc-driver.sh")
	os.WriteFile(driver, []byte("#!/bin/sh\nwhile IFS= read -r line && [ \"$line\" != quit ]; do\n  printf '\\033]7501;%s\\033\\\\' \"$line\"\ndone\n"), 0o755)
	c.Input(id, []byte(driver+"\n"))

	c.Input(id, []byte("state=working:app=claude-code:title="+b64("Refactor parser")+"\n"))
	p := wait("claude working", func(p PaneInfo) bool { return p.Agent == "claude" && p.State == "working" })
	if p.Icon != "agent-claude" || p.Title != "Refactor parser" {
		t.Errorf("working info: %+v", p)
	}

	// Sub-task blocked overrides root working; clearing sub-task restores working.
	c.Input(id, []byte("state=blocked:kind=permission:id=tool/bash:msg="+b64("Allow rm -rf build?")+"\n"))
	p = wait("subtask blocked", func(p PaneInfo) bool { return p.State == "blocked" })
	if p.Ask != "Allow rm -rf build?" || p.Title != "Refactor parser" {
		t.Errorf("blocked info: %+v", p)
	}

	c.Input(id, []byte("state=clear:id=tool\n"))
	p = wait("back to working after subtask clear", func(p PaneInfo) bool { return p.State == "working" })

	// Clear all records, then report an error as a non-agent CLI tool (terraform).
	c.Input(id, []byte("state=clear\n"))
	wait("cleared all", func(p PaneInfo) bool { return p.Agent == "" })

	c.Input(id, []byte("state=error:app=terraform:msg="+b64("2 resources failed")+"\n"))
	p = wait("terraform error", func(p PaneInfo) bool { return p.Agent == "terraform" && p.State == "error" })
	if p.Icon != "" || p.Ask != "2 resources failed" {
		t.Errorf("terraform error info: %+v", p)
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		desk.mu.Lock()
		notes := slices.Clone(desk.notes)
		desk.mu.Unlock()
		if len(notes) >= 2 {
			if notes[0] != ([2]string{"Claude Code needs you", "Allow rm -rf build?"}) {
				t.Errorf("first note = %q", notes[0])
			}
			if notes[1] != ([2]string{"terraform failed", "2 resources failed"}) {
				t.Errorf("second note = %q", notes[1])
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("expected 2 notifications, got %v", desk.notes)
		}
		time.Sleep(20 * time.Millisecond)
	}

	// Looking at the pane clears error to idle.
	if err := c.Show(ws, firstSess); err != nil {
		t.Fatal(err)
	}
	wait("seen clears error to idle", func(p PaneInfo) bool { return p.Agent == "terraform" && p.State == "idle" && p.Ask == "" })

	// Exiting the program back to the shell clears the tracked agent too.
	_ = otherSess
	c.Input(id, []byte("quit\n"))
	p = wait("shell after exit", func(p PaneInfo) bool { return p.Agent == "" })
	if p.State != "" || p.Icon != "" {
		t.Errorf("after exit: %+v", p)
	}
}

// End-to-end OSC 7577: per-pane OSC7577_TOKEN authentication, exact argv +
// cwd persistence across host restarts (not overwritten by manifest's
// generic --continue), forged reports ignored, and clear=1 on clean exit.
func TestOSC7577EndToEnd(t *testing.T) {
	if err := vt.Load(); err != nil {
		t.Skip(err)
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash")
	}
	home := t.TempDir()
	os.WriteFile(filepath.Join(home, ".bashrc"), []byte("PS1='$ '\n"), 0o600)
	t.Setenv("HOME", home)
	t.Setenv("SHELL", bash)
	shellDir := t.TempDir()
	if err := shellint.Install(shellDir); err != nil {
		t.Fatal(err)
	}

	work := t.TempDir()
	sub := filepath.Join(work, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "term.json")

	// Helper binary logic via a Go test helper process so no external
	// sha256 tool is required on Linux vs macOS.
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	h, path := startHost(t)
	h.ExitWhenEmpty = false
	h.ShellDir = shellDir
	h.Agents, _ = agent.Load("")
	if err := h.Remember(file, nil, true); err != nil {
		t.Fatal(err)
	}

	w := newWatcher()
	c := dial(t, path, w)
	if _, err := c.Open(work, ""); err != nil {
		t.Fatal(err)
	}
	st, _ := c.State()
	sess := st.Model.Workspaces[0].Sessions[0]
	first := sess.Focus
	second, err := c.Split(sess.ID, "right")
	if err != nil {
		t.Fatal(err)
	}
	c.Attach(first)
	c.Attach(second)
	w.waitFor(t, "prompts", func() bool {
		return strings.Contains(w.text(first), "$ ") && strings.Contains(w.text(second), "$ ")
	})

	// Pane 1 registers exact claude session resume + cwd=sub, plus a forged
	// attempt with a wrong token, and stays running when the host stops.
	cmd1 := fmt.Sprintf("INUA_HELPER_OSC7577='keep|%s' %s -test.run=^TestHelperOSC7577$\n", sub, exe)
	c.Input(first, []byte(cmd1))
	// Pane 2 registers a resume command, then cleanly clears it before exiting.
	cmd2 := fmt.Sprintf("INUA_HELPER_OSC7577='clear|%s' %s -test.run=^TestHelperOSC7577$\n", sub, exe)
	c.Input(second, []byte(cmd2))

	w.waitFor(t, "helpers ready", func() bool {
		return strings.Contains(w.text(first), "osc7577:registered") && strings.Contains(w.text(second), "osc7577:cleared")
	})

	h.Close()

	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var saved Saved
	if err := json.Unmarshal(b, &saved); err != nil {
		t.Fatalf("saved JSON: %v", err)
	}
	if sp := saved.Panes[first]; sp.Command != "claude --resume sess-uuid-99" || !sp.Resume || sp.Dir != sub {
		t.Fatalf("pane 1 saved as %+v, want exact resume in %s", sp, sub)
	}
	if sp := saved.Panes[second]; strings.Contains(sp.Command, "sess-cleared") || sp.Resume {
		t.Fatalf("pane 2 clear=1 not honoured: %+v", sp)
	}

	// Host 2 restores pane 1 into sub with the exact resume command unrun
	// (not rewritten to "claude --continue").
	h2, path2 := startHost(t)
	h2.ExitWhenEmpty = false
	h2.ShellDir = shellDir
	h2.Agents, _ = agent.Load("")
	if err := h2.Remember(file, nil, true); err != nil {
		t.Fatal(err)
	}
	w2 := newWatcher()
	c2 := dial(t, path2, w2)
	st2, err := c2.State()
	if err != nil {
		t.Fatal(err)
	}
	panes := st2.Model.Workspaces[0].Sessions[0].Tree.Panes()
	if len(panes) != 2 {
		t.Fatalf("restored panes: %v", panes)
	}
	c2.Attach(panes[0])
	realSub, _ := filepath.EvalSymlinks(sub)
	for _, p := range st2.Panes {
		if p.ID == panes[0] && p.Dir != sub && p.Dir != realSub {
			t.Errorf("restored pane 1 dir = %q, want %q", p.Dir, sub)
		}
	}
	w2.waitFor(t, "exact resume command at prompt", func() bool {
		return strings.Contains(w2.text(panes[0]), "claude --resume sess-uuid-99")
	})
	if strings.Contains(w2.text(panes[0]), "claude --continue") {
		t.Errorf("exact OSC 7577 resume was overwritten by manifest default: %q", w2.text(panes[0]))
	}
}

func TestHelperOSC7577(t *testing.T) {
	spec := os.Getenv("INUA_HELPER_OSC7577")
	if spec == "" {
		t.Skip("run by TestOSC7577EndToEnd in a pane")
	}
	mode, dir, _ := strings.Cut(spec, "|")
	tok := os.Getenv("OSC7577_TOKEN")
	os.Unsetenv("OSC7577_TOKEN")
	if tok == "" {
		fmt.Println("osc7577:no-token")
		return
	}
	pid := os.Getpid()
	now := time.Now().Unix()

	if mode == "keep" {
		argv := strings.Join([]string{b64("claude"), b64("--resume"), b64("sess-uuid-99")}, ",")
		body := fmt.Sprintf("pid=%d:time=%d:argv=%s:cwd=%s", pid, now, argv, b64(dir))
		fmt.Printf("\x1b]7577;%s:mac=%s\x1b\\", body, osc7577MAC(body, tok))
		// A forged payload with a bad token must be ignored.
		forged := fmt.Sprintf("pid=%d:time=%d:argv=%s", pid, now, b64("rm"))
		fmt.Printf("\x1b]7577;%s:mac=%s\x1b\\", forged, osc7577MAC(forged, "wrong-token"))
		fmt.Println("osc7577:registered")
		var line string
		fmt.Scanln(&line)
		return
	}

	argv := strings.Join([]string{b64("claude"), b64("--resume"), b64("sess-cleared")}, ",")
	body := fmt.Sprintf("pid=%d:time=%d:argv=%s:cwd=%s", pid, now, argv, b64(dir))
	fmt.Printf("\x1b]7577;%s:mac=%s\x1b\\", body, osc7577MAC(body, tok))
	clearBody := fmt.Sprintf("pid=%d:time=%d:clear=1", pid, now)
	fmt.Printf("\x1b]7577;%s:mac=%s\x1b\\", clearBody, osc7577MAC(clearBody, tok))
	fmt.Println("osc7577:cleared")
}
