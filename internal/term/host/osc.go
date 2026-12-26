package host

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lyricat/inua/internal/term/agent"
)

// Streaming parser and decoders for OSC 7501 (Program Status Protocol)
// and OSC 7577 (Program Resume Protocol). The VT engine ignores unknown
// OSC numbers on its own; scanning the raw PTY stream in Go avoids an ABI
// bump on libinua-vt and works even without it.

const (
	oscCodeStatus = 7501
	oscCodeResume = 7577

	maxOSC7501Body = 4096
	maxOSCBody     = 16384
)

type oscScanState uint8

const (
	oscGround oscScanState = iota
	oscEsc
	oscNum
	oscBody
	oscBodyEsc
	oscSkip
	oscSkipEsc
)

// oscScanner extracts OSC 7501 and OSC 7577 bodies across arbitrary PTY
// read chunks. Only 7-bit ESC ] and BEL / ESC \ are recognized so UTF-8
// continuation bytes (such as 0x9d / 0x9c) are never mistaken for C1
// controls.
type oscScanner struct {
	state  oscScanState
	code   int
	digits int
	over   bool
	buf    []byte
}

func (s *oscScanner) feed(b []byte, fn func(code int, body string)) {
	for i := 0; i < len(b); i++ {
		if s.state == oscGround {
			j := bytes.IndexByte(b[i:], 0x1b)
			if j < 0 {
				return
			}
			i += j
			s.state = oscEsc
			continue
		}
		c := b[i]
		switch s.state {
		case oscEsc:
			switch c {
			case ']':
				s.state, s.code, s.digits = oscNum, 0, 0
			case 0x1b:
			default:
				s.state = oscGround
			}
		case oscNum:
			switch {
			case c >= '0' && c <= '9':
				s.digits++
				if s.digits > 5 {
					s.state = oscSkip
					continue
				}
				s.code = s.code*10 + int(c-'0')
			case c == ';':
				if s.digits > 0 && (s.code == oscCodeStatus || s.code == oscCodeResume) {
					s.state, s.over, s.buf = oscBody, false, s.buf[:0]
				} else {
					s.state = oscSkip
				}
			case c == 0x07, c == 0x18, c == 0x1a:
				s.state = oscGround
			case c == 0x1b:
				s.state = oscSkipEsc
			default:
				s.state = oscSkip
			}
		case oscBody:
			switch c {
			case 0x07:
				s.state = oscGround
				if !s.over {
					fn(s.code, string(s.buf))
				}
			case 0x1b:
				s.state = oscBodyEsc
			case 0x18, 0x1a:
				s.state = oscGround
			default:
				if !s.over {
					if len(s.buf) < maxOSCBody {
						s.buf = append(s.buf, c)
					} else {
						s.over = true
					}
				}
			}
		case oscBodyEsc:
			switch c {
			case '\\':
				s.state = oscGround
				if !s.over {
					fn(s.code, string(s.buf))
				}
			case ']':
				s.state, s.code, s.digits = oscNum, 0, 0
			case 0x1b:
				s.state = oscSkipEsc
			default:
				s.state = oscGround
			}
		case oscSkip:
			switch c {
			case 0x07, 0x18, 0x1a:
				s.state = oscGround
			case 0x1b:
				s.state = oscSkipEsc
			}
		case oscSkipEsc:
			switch c {
			case '\\':
				s.state = oscGround
			case ']':
				s.state, s.code, s.digits = oscNum, 0, 0
			case 0x1b:
			default:
				s.state = oscGround
			}
		}
	}
}

// osc7501QueryReply is sent back to a program probing ESC ] 7501 ; ? ST.
var osc7501QueryReply = []byte("\x1b]7501;?\x1b\\")

type osc7501Report struct {
	Query       bool
	Clear       bool
	State       agent.State
	ID          string
	Kind        string
	App         string
	Title       string
	Msg         string
	Progress    int
	HasProgress bool
}

// parseOSC7501 validates and decodes an OSC 7501 payload; invalid reports
// return ok=false so the caller discards the whole report.
func parseOSC7501(body string) (osc7501Report, bool) {
	if body == "?" {
		return osc7501Report{Query: true}, true
	}
	if body == "" || len(body) > maxOSC7501Body {
		return osc7501Report{}, false
	}
	var r osc7501Report
	hasState := false
	for _, part := range strings.Split(body, ":") {
		k, v, ok := strings.Cut(part, "=")
		if !ok || !validOSCKey(k) {
			return osc7501Report{}, false
		}
		switch k {
		case "state":
			hasState = true
			r.Clear = false
			switch v {
			case "idle":
				r.State = agent.Idle
			case "working":
				r.State = agent.Working
			case "blocked":
				r.State = agent.Blocked
			case "done":
				r.State = agent.Done
			case "error":
				r.State = agent.Error
			case "clear":
				r.Clear, r.State = true, ""
			default:
				return osc7501Report{}, false
			}
		case "id":
			if !validOSC7501ID(v) {
				return osc7501Report{}, false
			}
			r.ID = v
		case "kind":
			switch v {
			case "permission", "question", "auth":
				r.Kind = v
			default:
				return osc7501Report{}, false
			}
		case "progress":
			n, ok := parseProgress(v)
			if !ok {
				return osc7501Report{}, false
			}
			r.Progress, r.HasProgress = n, true
		case "app":
			if !validOSCApp(v) {
				return osc7501Report{}, false
			}
			r.App = v
		case "title":
			s, ok := decodeOSCText(v, 256, 192, true)
			if !ok {
				return osc7501Report{}, false
			}
			r.Title = s
		case "msg":
			s, ok := decodeOSCText(v, 2732, 2048, true)
			if !ok {
				return osc7501Report{}, false
			}
			r.Msg = s
		}
	}
	if !hasState {
		return osc7501Report{}, false
	}
	if r.Kind != "" && r.State != agent.Blocked {
		return osc7501Report{}, false
	}
	if r.HasProgress && r.State != agent.Working && r.State != agent.Blocked {
		return osc7501Report{}, false
	}
	return r, true
}

func validOSCKey(s string) bool {
	if len(s) == 0 || len(s) > 32 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

func validOSCApp(s string) bool {
	if len(s) == 0 || len(s) > 32 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '.' || c == '+' || c == '-') {
			return false
		}
	}
	return true
}

func validOSC7501ID(s string) bool {
	if len(s) == 0 || len(s) > 128 {
		return false
	}
	segs := strings.Split(s, "/")
	if len(segs) > 8 {
		return false
	}
	for _, seg := range segs {
		if len(seg) == 0 || len(seg) > 32 {
			return false
		}
		for i := 0; i < len(seg); i++ {
			c := seg[i]
			if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
				c == '_' || c == '.' || c == ',' || c == '+' || c == '-') {
				return false
			}
		}
	}
	return true
}

func parseProgress(s string) (int, bool) {
	if len(s) == 0 || len(s) > 3 {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	return n, err == nil && n >= 0 && n <= 100
}

// decodeOSCText decodes a standard Base64 UTF-8 string (padding optional),
// rejecting control characters and optionally stripping invisible bidi
// formatting characters.
func decodeOSCText(enc string, maxEnc, maxDec int, stripBidi bool) (string, bool) {
	if len(enc) > maxEnc {
		return "", false
	}
	var b []byte
	var err error
	if strings.HasSuffix(enc, "=") {
		b, err = base64.StdEncoding.DecodeString(enc)
	} else {
		b, err = base64.RawStdEncoding.DecodeString(enc)
	}
	if err != nil || len(b) > maxDec || !utf8.Valid(b) {
		return "", false
	}
	s := string(b)
	for _, r := range s {
		if r <= 0x1f || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			return "", false
		}
	}
	if stripBidi {
		s = strings.Map(func(r rune) rune {
			switch {
			case r >= 0x200b && r <= 0x200f, r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069, r == 0xfeff:
				return -1
			}
			return r
		}, s)
	}
	return s, true
}

// ---- OSC 7577 (Program Resume Protocol) ----

const osc7577Window = 60 // seconds of allowed clock drift

type osc7577Disposition uint8

const (
	osc7577Ignore osc7577Disposition = iota // unauthenticated or stale: leave state alone
	osc7577Reject                           // authenticated but malformed: purge owner's record
	osc7577Accept                           // authenticated and valid
)

type osc7577Report struct {
	PID   int
	Time  int64
	Clear bool
	Argv  []string
	CWD   string
}

// newOSC7577Token generates a per-pane random token for OSC7577_TOKEN.
func newOSC7577Token() string {
	var b [24]byte
	if _, err := rand.Read(b[:]); err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(b[:])
}

func osc7577MAC(body, token string) string {
	sum := sha256.Sum256([]byte(body + ":" + token))
	return hex.EncodeToString(sum[:])
}

// parseOSC7577 authenticates and validates an OSC 7577 payload.
func parseOSC7577(payload, token string, now time.Time) (osc7577Report, osc7577Disposition) {
	if token == "" || payload == "" || len(payload) > maxOSCBody {
		return osc7577Report{}, osc7577Ignore
	}
	i := strings.LastIndex(payload, ":mac=")
	if i <= 0 {
		return osc7577Report{}, osc7577Ignore
	}
	body, gotMAC := payload[:i], payload[i+len(":mac="):]
	if len(gotMAC) != 64 || !isLowerHex(gotMAC) {
		return osc7577Report{}, osc7577Ignore
	}
	wantMAC := osc7577MAC(body, token)
	if subtle.ConstantTimeCompare([]byte(gotMAC), []byte(wantMAC)) != 1 {
		return osc7577Report{}, osc7577Ignore
	}

	parts := strings.Split(body, ":")
	var (
		r                            osc7577Report
		hasPID, hasTime              bool
		hasArgv, hasClear, hasCWD    bool
		rawArgv, rawClear, rawCWD    string
		rawNeed                      string
		hasNeed, badSyntax, dupedMAC bool
	)
	for _, part := range parts {
		k, v, ok := strings.Cut(part, "=")
		if !ok || !validOSCKey(k) {
			badSyntax = true
			continue
		}
		switch k {
		case "mac":
			dupedMAC = true
		case "pid":
			n, ok := parsePositiveInt(v)
			if !ok {
				return osc7577Report{}, osc7577Ignore
			}
			r.PID, hasPID = n, true
		case "time":
			ts, ok := parseUnixSeconds(v)
			if !ok {
				return osc7577Report{}, osc7577Ignore
			}
			r.Time, hasTime = ts, true
		case "argv":
			rawArgv, hasArgv = v, true
		case "clear":
			rawClear, hasClear = v, true
		case "cwd":
			rawCWD, hasCWD = v, true
		case "need":
			rawNeed, hasNeed = v, true
		}
	}
	if !hasPID || !hasTime {
		return osc7577Report{}, osc7577Ignore
	}
	diff := now.Unix() - r.Time
	if diff < -osc7577Window || diff > osc7577Window {
		return osc7577Report{}, osc7577Ignore
	}
	reject := func() (osc7577Report, osc7577Disposition) {
		return osc7577Report{PID: r.PID, Time: r.Time}, osc7577Reject
	}
	if badSyntax || dupedMAC {
		return reject()
	}
	if hasNeed && rawNeed != "" {
		for _, k := range strings.Split(rawNeed, ",") {
			switch k {
			case "pid", "time", "argv", "clear", "cwd", "need", "mac":
			default:
				return reject()
			}
		}
	}
	if hasArgv == hasClear {
		return reject()
	}
	if hasClear {
		if rawClear != "1" || hasCWD {
			return reject()
		}
		r.Clear = true
		return r, osc7577Accept
	}
	if rawArgv == "" {
		return reject()
	}
	elems := strings.Split(rawArgv, ",")
	if len(elems) > 256 {
		return reject()
	}
	argv := make([]string, len(elems))
	for idx, elem := range elems {
		arg, ok := decodeOSCText(elem, 5464, 4096, false)
		if !ok || (idx == 0 && arg == "") {
			return reject()
		}
		argv[idx] = arg
	}
	r.Argv = argv
	if hasCWD {
		cwd, ok := decodeOSCText(rawCWD, 5464, 4096, false)
		if !ok || cwd == "" || !filepath.IsAbs(cwd) {
			return reject()
		}
		r.CWD = cwd
	}
	return r, osc7577Accept
}

func isLowerHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func parsePositiveInt(s string) (int, bool) {
	if len(s) == 0 {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	return n, err == nil && n > 0
}

func parseUnixSeconds(s string) (int64, bool) {
	if len(s) == 0 {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil && n > 0
}

// quoteArgv formats an argument vector as a single shell-safe command
// line, matching how running() quotes arguments for restoration at the
// shell's prompt.
func quoteArgv(args []string) string {
	if len(args) == 0 {
		return ""
	}
	out := make([]string, len(args))
	for i, a := range args {
		if a == "" || strings.ContainsAny(a, " \t\n'\"\\$`*?[]{}()<>|&;#~") {
			out[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		} else {
			out[i] = a
		}
	}
	return strings.Join(out, " ")
}
