package main

import (
	"encoding/json"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/beefysalad/kaze-terminal/internal/accounts"
	"github.com/beefysalad/kaze-terminal/internal/notify"
)

const (
	stdinCap       = 2 << 20 // a Write's tool_input carries the whole file
	stdinWait      = 300 * time.Millisecond
	notifyTotal    = time.Second // Claude Code waits on its hooks, so never take longer
	reasonMaxRunes = 120
	doneMaxRunes   = 160 // the start of Claude's last reply on a done alert's card
)

// codexSpawn is Codex's tool that starts a helper; codexDefaultRole is the
// agent_type its SubagentStart reports when the call named none.
const (
	codexSpawn       = "spawn_agent"
	codexDefaultRole = "default"
)

// grokHookEnv is set by Grok for each hook it runs. Grok also runs the hooks in
// Claude Code's settings.json, where kaze's command names no agent.
const grokHookEnv = "GROK_HOOK_EVENT"

// quietNotification are Claude Code notification types that don't need the
// owner: "idle for a minute" and a finished login. Any other type, or none
// (older Claude Code), is an alert.
var quietNotification = map[string]bool{"idle_prompt": true, "auth_success": true}

// runNotify is the quiet compatibility entry used by existing Claude tests.
// The command entry uses runNotifyOutput for Codex Stop JSON. It always
// returns 0 and prints nothing: an alert is a nicety and must never fail or
// slow the hook.
func runNotify(args []string, stdin io.Reader, env func(string) string) int {
	return runNotifyOutput(args, stdin, env, io.Discard)
}

func notifyArgs(args []string) (notify.Kind, string, bool) {
	agent := ""
	if len(args) == 3 && args[1] == "--agent" && (args[2] == "codex" || args[2] == "claude") {
		agent = args[2]
	} else if len(args) != 1 {
		return "", "", false
	}
	kind := notify.Kind(args[0])
	switch kind {
	case notify.KindDone, notify.KindNeeds, notify.KindPrompt, notify.KindSession, notify.KindInterrupt:
		return kind, agent, true
	case notify.KindAgentStart, notify.KindAgentStop, notify.KindTool:
		return kind, agent, true
	}
	return "", "", false
}

func runNotifyOutput(args []string, stdin io.Reader, env func(string) string, stdout io.Writer) (code int) {
	// Exit 2 from a hook is a blocking error for Claude Code, so a panic must still exit 0.
	defer func() {
		if recover() != nil {
			code = 0
		}
	}()
	kind, agent, ok := notifyArgs(args)
	if !ok {
		return 0
	}
	// Codex requires JSON on stdout from Stop and SubagentStop hooks.
	if (kind == notify.KindDone || kind == notify.KindAgentStop) && agent == "codex" {
		defer func() { _, _ = io.WriteString(stdout, "{}\n") }()
	}
	start := time.Now()
	addr, token, tab, ok := kazeTab(env)
	if !ok {
		return 0 // not run from a kaze tab
	}
	if env(grokHookEnv) != "" {
		return 0 // Grok running Claude's hooks: this tab's agent is not Claude
	}
	msg := notify.Msg{Tab: tab, Kind: kind, Agent: agent}
	if agent != "codex" {
		msg.ConfigDir = claudeDir(env)
	}
	if stdin != nil {
		var hook struct {
			Message    string          `json:"message"`
			Type       string          `json:"notification_type"`
			Prompt     string          `json:"prompt"`
			Session    string          `json:"session_id"`
			Transcript string          `json:"transcript_path"`
			Cwd        string          `json:"cwd"`
			AgentID    string          `json:"agent_id"`
			AgentType  string          `json:"agent_type"`
			ToolName   string          `json:"tool_name"`
			ToolInput  json.RawMessage `json:"tool_input"`
			Last       string          `json:"last_assistant_message"`
			Source     string          `json:"source"`
		}
		parsed := json.Unmarshal(readStdinLimited(stdin, stdinWait), &hook) == nil
		if parsed && kind == notify.KindPrompt && agent == "codex" && hook.AgentID != "" {
			// A Codex helper's input is not the owner's prompt: it starts that
			// helper's next turn, which reopens it if it had finished.
			kind = notify.KindAgentStart
			msg.Kind = kind
			msg.TaskPrompt = notify.FitReport(strings.TrimSpace(hook.Prompt), notify.MaxPrompt)
		}
		if parsed && kind == notify.KindSession && agent != "codex" && hook.Source == notify.SourceCompact {
			if hook.AgentID != "" {
				return 0 // a subagent compacted; the session goes on
			}
			msg.Source = notify.SourceCompact
		}
		if parsed && kind == notify.KindInterrupt && agent != "codex" && hook.AgentID != "" {
			return 0 // only a subagent's turn ended
		}
		var docs []string
		if parsed && kind == notify.KindTool {
			docs = docPaths(hook.ToolName, hook.ToolInput, hook.Cwd)
		}
		if !agentMsg(&msg, kind, parsed, hook.AgentID, hook.AgentType, hook.ToolName, hook.ToolInput, hook.Last) {
			if len(docs) == 0 {
				return 0 // nothing kaze shows: a main-conversation tool call, or unreadable
			}
			kind, msg.Kind, msg.Docs = notify.KindDoc, notify.KindDoc, docs
		} else if msg.Kind == notify.KindTool && msg.AgentID != "" {
			msg.Docs = docs
		}
		if parsed {
			msg.Session = cut(hook.Session, notify.MaxSession)
			msg.Transcript, msg.Cwd = cut(hook.Transcript, notify.MaxPath), cut(hook.Cwd, notify.MaxPath)
			if kind == notify.KindPrompt {
				msg.Command, msg.Args = agentPromptCommand(hook.Prompt, agent)
				if !notify.ValidAgentCommand(msg.Command, agent) {
					msg.Command = "" // an oversized word would push the message past the server's cap
				}
				msg.Args = notify.CleanArgs(msg.Args)
			}
			if kind == notify.KindNeeds && agent != "codex" && quietNotification[hook.Type] {
				return 0
			}
			msg.Reason = trimRunes(hook.Message, reasonMaxRunes)
			if kind == notify.KindDone && hook.Message == "" {
				msg.Reason = replyStart(hook.Last, doneMaxRunes)
			}
		}
	} else if kind == notify.KindTool || kind == notify.KindAgentStart || kind == notify.KindAgentStop {
		return 0
	}
	if left := notifyTotal - time.Since(start); left > 0 {
		_ = notify.Send(addr, token, msg, left)
	}
	return 0
}

// promptCommand splits a prompt that starts with a slash command into the
// command and the rest of its first line; any other prompt gives two empties.
func promptCommand(prompt string) (cmd, args string) { return agentPromptCommand(prompt, "claude") }

func agentPromptCommand(prompt, agent string) (cmd, args string) {
	p := strings.TrimLeftFunc(prompt, unicode.IsSpace)
	if len(p) < 2 || (p[0] != '/' && !(agent == "codex" && p[0] == '$')) {
		return "", ""
	}
	line := p
	if i := strings.IndexByte(p, 10); i >= 0 { // first line only
		line = p[:i]
	}
	line = strings.TrimSpace(line)
	if i := strings.IndexFunc(line, unicode.IsSpace); i >= 0 {
		return line[:i], strings.TrimSpace(line[i:])
	}
	return line, ""
}

// kazeTab is where to send from this tab; ok is false outside a kaze tab.
func kazeTab(env func(string) string) (addr, token string, tab int, ok bool) {
	addr, token = env("KAZE_NOTIFY"), env("KAZE_NOTIFY_TOKEN")
	tab, err := strconv.Atoi(env("KAZE_TAB_ID"))
	return addr, token, tab, addr != "" && token != "" && err == nil && tab > 0
}

// claudeDir is the folder of the Claude that ran this command. Its hooks and
// status line get its environment, so this holds however Claude was started.
func claudeDir(env func(string) string) string {
	dir := env(accounts.EnvVar)
	if dir == "" {
		return notify.ConfigDefault
	}
	return notify.CleanConfigDir(dir)
}

// readStdinLimited returns what arrived within wait, at most stdinCap bytes. The
// reader goroutine may outlive the call when the pipe never closes; the process
// exits right after, so that is fine.
func readStdinLimited(r io.Reader, wait time.Duration) []byte {
	var (
		mu  sync.Mutex
		buf []byte
	)
	done := make(chan struct{})
	go func() {
		defer close(done)
		chunk := make([]byte, 4096)
		for {
			n, err := r.Read(chunk)
			mu.Lock()
			room := stdinCap - len(buf)
			buf = append(buf, chunk[:min(n, room)]...)
			full := len(buf) >= stdinCap
			mu.Unlock()
			if err != nil || full {
				return
			}
		}
	}()
	select {
	case <-done:
	case <-time.After(wait):
	}
	mu.Lock()
	defer mu.Unlock()
	return append([]byte(nil), buf...)
}

// replyStart is the plain start of a reply for a card: markdown marks dropped
// (bold, italic and code marks anywhere, a heading's #s before a space, a
// quote or list mark at the start of a line), every whitespace run one space,
// at most n runes.
func replyStart(s string, n int) string {
	s = trimRunes(s, 4*n+64) // the card shows n runes; a long reply costs no more
	var b strings.Builder
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if h := strings.TrimLeft(line, "#"); h != line && (h == "" || h[0] == ' ' || h[0] == '\t') {
			line = strings.TrimSpace(h) // a heading's marks, not "#123"
		}
		for _, m := range []string{"> ", "- ", "* "} {
			if strings.HasPrefix(line+" ", m) {
				line = line[min(len(m), len(line)):]
				break
			}
		}
		b.WriteString(line)
		b.WriteByte(' ')
	}
	s = strings.NewReplacer("**", "", "__", "", "`", "").Replace(b.String())
	return trimRunes(strings.Join(strings.Fields(s), " "), n)
}

func trimRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// stdinForNotify is nil when stdin is a terminal or missing (windowsgui builds
// may have no console), so nothing waits on a keyboard.
func stdinForNotify() io.Reader {
	fi, err := os.Stdin.Stat()
	if err != nil || fi.Mode()&os.ModeCharDevice != 0 {
		return nil
	}
	return os.Stdin
}

// agentMsg fills the subagent fields for the subagent kinds and needs, and
// says whether the message is worth sending. Only an Agent call or a step
// inside a subagent sends a tool message.
func agentMsg(m *notify.Msg, kind notify.Kind, parsed bool, id, typ, tool string, input json.RawMessage, last string) bool {
	switch kind {
	case notify.KindNeeds:
		if parsed {
			m.AgentID, m.AgentType = id, typ
		}
		return true
	case notify.KindAgentStart, notify.KindAgentStop:
		if !parsed || id == "" {
			return false
		}
		m.AgentID, m.AgentType = id, typ
		if kind == notify.KindAgentStop {
			m.Report = notify.FitReport(last, notify.MaxReport)
		}
		return true
	case notify.KindTool:
		if !parsed {
			return false
		}
		if id != "" {
			m.AgentID, m.AgentType, m.Tool = id, typ, tool
			m.Summary = toolSummary(tool, input)
			return true
		}
		if tool != "Agent" && tool != "Task" && tool != codexSpawn {
			return false
		}
		var call struct {
			Description string `json:"description"`
			Type        string `json:"subagent_type"`
			Prompt      string `json:"prompt"`
			TaskName    string `json:"task_name"`  // Codex
			Message     string `json:"message"`    // Codex
			AgentType   string `json:"agent_type"` // Codex
		}
		_ = json.Unmarshal(input, &call)
		desc, typ, prompt := call.Description, call.Type, call.Prompt
		if tool == codexSpawn {
			desc, typ, prompt = call.TaskName, call.AgentType, call.Message
			if desc == "" {
				desc, _, _ = strings.Cut(strings.TrimSpace(call.Message), "\n")
			}
			if typ == "" {
				typ = codexDefaultRole // what SubagentStart reports when none is named
			}
		}
		m.Tool, m.Description, m.AgentType = "Agent", trimRunes(strings.TrimSpace(desc), reasonMaxRunes), typ
		m.TaskPrompt = notify.FitReport(prompt, notify.MaxPrompt) // the UI trims blank lines only (#106)
		return true
	}
	return true
}

// cut caps s at n bytes on a rune boundary.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
