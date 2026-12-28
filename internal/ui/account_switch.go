package ui

import (
	"os"
	"strings"
	"time"

	"github.com/beefysalad/kaze-terminal/internal/accounts"
	ctl "github.com/beefysalad/kaze-terminal/internal/control"
	"github.com/beefysalad/kaze-terminal/internal/procs"
	"github.com/beefysalad/kaze-terminal/internal/sessionstate"
	"github.com/beefysalad/kaze-terminal/internal/tabs"
	"github.com/beefysalad/kaze-terminal/internal/term"
	"github.com/beefysalad/kaze-terminal/internal/workspaces"
)

const (
	// switchQuitFor is how long Claude may take to quit and give the prompt back.
	switchQuitFor = 10 * time.Second
	// switchSettle is how long Claude must have been idle: right after a reply it
	// may go on by itself with a queued message.
	switchSettle = 700 * time.Millisecond
	// switchQuiet is how long a tab must print nothing before a Claude that never
	// said it was done counts as idle. Without the optional Interrupt and StopFailure
	// hooks nothing reports a reply that the owner interrupted or that a usage limit
	// ended, and a working Claude keeps its timer moving.
	switchQuiet = 20 * time.Second
	// switchStill is how long an idle Claude must also have printed nothing. It can
	// go on without a new prompt: after compacting, or when a Stop hook, a goal or a
	// finished background command sends it on. Working, it prints all the time; idle
	// at its prompt, nothing.
	switchStill = 2 * time.Second
	// switchNoise is how long to wait for that. A status line with a clock never
	// stops.
	switchNoise = 2 * time.Minute
	// switchAgain is when a Claude still in front is told to quit once more: an open
	// menu takes the first keys to close itself.
	switchAgain = 1500 * time.Millisecond
	// switchReopenFor is how long messages from other tabs stay out of a reopened
	// Claude that has not reported in: it may be asking the owner about the account.
	switchReopenFor = 5 * time.Minute
	// switchPoll is how often a closing tab is looked at. A shell that marks no
	// prompt gives no other sign.
	switchPoll = 100 * time.Millisecond
)

// errSwitching holds a message from another tab back while Claude is closed and
// reopened: its text must not land in the shell.
var errSwitching = &ctl.Error{Code: ctl.CodeBusy, Message: "that tab is changing its Claude account, and its owner may have to answer Claude there first; try again later"}

// tabFront is what is in front of a tab's pty.
type tabFront int

const (
	frontUnknown tabFront = iota // the platform can't tell
	frontShell                   // the tab's own shell: at its prompt
	frontClaude
	frontOther
)

func defaultFront(t *tabs.Tab) tabFront {
	pg, root := t.Session.Foreground(), t.Session.RootPID()
	if pg == 0 || root == 0 {
		return frontUnknown
	}
	switch agent := procs.Agent(pg); {
	case agent == "claude":
		return frontClaude
	case agent == "" && pg == root:
		return frontShell
	}
	return frontOther
}

func (win *window) frontOf(t *tabs.Tab) tabFront {
	if win.accts.front == nil {
		win.accts.front = defaultFront
	}
	return win.accts.front(t)
}

// accountSwitch is one tab on its way to another account.
type accountSwitch struct {
	from, to string
	closing  bool // Claude was told to quit; before that the switch waits for it to be idle
	due      time.Time
	again    time.Time // when to tell it once more; zero after that
	prompts  uint64    // shellSeq when Claude was told to quit
	shellAt  time.Time // when the shell was first seen in front again
	line     string    // typed once the shell is back
	target   *controlSession
	since    time.Time // when the owner asked for it
	noisy    time.Time // since when only the tab's output holds it back
	out      uint64    // the tab's output count, and when it last moved
	outAt    time.Time
	watched  bool // out and outAt are set
}

// reopening is a tab whose chat Kaze has just reopened, until that Claude reports in.
type reopening struct {
	target *controlSession
	typed  time.Time
	seq    uint64 // shellSeq then
}

// printed is when s last printed, as far as the switch saw.
func (sw *accountSwitch) printed(s *term.Session, now time.Time) time.Time {
	switch out := s.OutputSeq(); {
	case !sw.watched:
		sw.watched, sw.out, sw.outAt = true, out, s.LastOutputTime()
	case out != sw.out:
		sw.out, sw.outAt = out, now
	}
	return sw.outAt
}

// canSwitchHere is why the tab in front is not one that changes account, or "".
func (win *window) canSwitchHere(t *tabs.Tab) string {
	const only = " Only new tabs changed."
	switch {
	case t.Exited:
		return "This tab's shell has exited." + only
	case t.Role == "worker" || t.Parent != 0:
		return "A worker stays on its parent's account." + only
	case workspaces.KindOf(win.opt.Shell) == workspaces.ShellUnknown:
		return "Kaze can't switch " + progName(win.opt.Shell) + " in an open tab." + only
	}
	if m := win.bannerMember(t); m != nil && !m.run.Settled() {
		return "This tab is still starting." + only
	}
	a := win.agentOf(t.ID)
	switch front := win.frontOf(t); {
	case win.accts.reopening[t.ID] != nil:
		return "Claude is still opening in this tab." + only
	case front == frontShell && win.runsHere(t):
		return "A command in this tab may be waiting for an answer." + only
	case front == frontShell:
		return ""
	case a.agentName() == "claude" && front != frontOther:
		if win.accts.of(t) == accounts.Other {
			return "This Claude uses a folder that is not one of your accounts." + only
		}
		if !sessionstate.ValidID(a.session) {
			return "Kaze does not know this Claude's chat: its hooks are off or it has just started." + only
		}
		return ""
	case front == frontClaude:
		return "Kaze does not know this Claude's chat: its hooks are off or it has just started." + only
	}
	return "Another program runs in this tab." + only
}

// runsHere says whether the shell in front of t still runs something, such as a
// sourced script that asks a question.
func (win *window) runsHere(t *tabs.Tab) bool {
	target, err := win.control.session(workerID(t.ID))
	return err == nil && target.runs()
}

// pickAccount makes id the account of new tabs, and of the tab in front where
// that is safe. UI goroutine only.
func (win *window) pickAccount(id string) {
	st := win.accts.store
	if !win.accts.several() || !st.Has(id) {
		return
	}
	defer win.redraw()
	name := st.Name(id)
	t := win.mgr.Active()
	var sw *accountSwitch
	if t != nil {
		sw = win.accts.switches[t.ID]
	}
	if sw != nil && sw.closing {
		win.note("This tab is still changing to " + st.Name(sw.to) + ".")
		return
	}
	from := win.shownAccount(t)
	why := ""
	if t != nil && from != id {
		if why = win.canSwitchHere(t); why == "" && win.draftIn(t) {
			win.note("There is unsent text in this tab. Send or clear it, then switch to " + name + ".")
			return
		}
	}
	if err := st.Pick(id); err != nil {
		win.note("Could not switch account: " + err.Error())
		return
	}
	if t == nil {
		win.note("New tabs use " + name + ".")
		return
	}
	if sw != nil {
		win.dropSwitch(t.ID, sw)
	}
	switch {
	case from == id && sw != nil:
		win.note("Switch cancelled. This tab stays on " + name + ".")
	case from == id:
		win.note("New tabs use " + name + ".")
	case why != "":
		win.note(why + " They use " + name + ".")
	default:
		if win.accts.switches == nil {
			win.accts.switches = map[tabs.TabID]*accountSwitch{}
		}
		win.accts.switches[t.ID] = &accountSwitch{from: from, to: id, since: win.wsNow()}
		win.mgr.Watch(t.ID, true) // it may finish in the background
		win.switchTick(win.wsNow())
		if s := win.accts.switches[t.ID]; s != nil && !s.closing {
			win.note("This tab changes to " + name + " when Claude is done.")
		}
	}
}

// flipAccount is the shortcut: the other account, or the list with three or more.
func (win *window) flipAccount() {
	if !win.accts.several() {
		return
	}
	list := win.accts.store.List()
	if len(list) > 2 {
		win.toggleAccountPopover()
		return
	}
	t := win.mgr.Active()
	now := win.shownAccount(t)
	if t != nil {
		if sw := win.accts.switches[t.ID]; sw != nil {
			now = sw.to // again: back to where it was
		}
	}
	if now == list[0].ID {
		win.pickAccount(list[1].ID)
	} else {
		win.pickAccount(list[0].ID)
	}
}

func (win *window) redraw() {
	if win.w != nil {
		win.w.Invalidate()
	}
}

func (win *window) draftIn(t *tabs.Tab) bool {
	target, err := win.control.session(workerID(t.ID))
	return err == nil && target.owner.typing()
}

// claudeBusy says whether Claude in t is mid-reply, asks something, or is about to
// get a message. at is when to look again if only time has to pass.
func (win *window) claudeBusy(t *tabs.Tab, sw *accountSwitch, target *controlSession, now time.Time) (busy bool, at time.Time) {
	a := win.agentOf(t.ID)
	printed := sw.printed(t.Session, now)
	noisy := sw.noisy
	sw.noisy = time.Time{}
	if win.alerts.markOf(t.ID) == markNeeds || target.owner.busy() || target.owner.asks() {
		return true, at
	}
	if a.running || win.subs.Active(int(t.ID)) > 0 {
		quiet := printed
		if quiet.Before(sw.since) {
			quiet = sw.since
		}
		if quiet = quiet.Add(switchQuiet); now.Before(quiet) {
			return true, quiet
		}
	}
	if due := a.idled.Add(switchSettle); now.Before(due) {
		return true, due
	}
	if p := target.pending.Load(); p != 0 {
		if due := time.Unix(0, p).Add(controlPendingGrace); now.Before(due) {
			return true, due
		}
	}
	if still := printed.Add(switchStill); now.Before(still) {
		if sw.noisy = noisy; noisy.IsZero() {
			sw.noisy = now
		}
		return true, still
	}
	return false, at
}

// switchTick moves every switching tab along. It returns when it must run again
// by itself.
func (win *window) switchTick(now time.Time) (wake time.Time, ok bool) {
	for id, sw := range win.accts.switches {
		t := win.mgr.Lookup(id)
		if t == nil {
			win.dropSwitch(id, sw)
			continue
		}
		var at time.Time
		if exited, _ := t.Session.Exited(); exited {
			win.dropSwitch(id, sw)
		} else if sw.closing {
			at = win.finishSwitch(t, sw, now)
		} else {
			at = win.beginSwitch(t, sw, now)
		}
		if !at.IsZero() && (!ok || at.Before(wake)) {
			wake, ok = at, true
		}
	}
	for id, r := range win.accts.reopening {
		if at := win.reopenTick(id, r, now); !at.IsZero() && (!ok || at.Before(wake)) {
			wake, ok = at, true
		}
	}
	return wake, ok
}

func (win *window) dropSwitch(id tabs.TabID, sw *accountSwitch) {
	delete(win.accts.switches, id)
	win.freeTab(id, sw.target)
}

// freeTab lets messages from other tabs into id again.
func (win *window) freeTab(id tabs.TabID, target *controlSession) {
	win.mgr.Watch(id, false)
	if target != nil {
		target.switching.Store(false)
		win.publishControl() // delivers what waited
	}
	win.redraw()
}

// switchHolds says whether Kaze itself is closing or reopening the Claude in id:
// the shell in front meanwhile does not mean that the owner left the chat.
func (win *window) switchHolds(id tabs.TabID) bool {
	sw := win.accts.switches[id]
	return sw != nil && sw.closing || win.accts.reopening[id] != nil
}

// reopenTick ends the wait for the Claude that Kaze reopened in id when it did not
// start or never reports in. It returns when to look again.
func (win *window) reopenTick(id tabs.TabID, r *reopening, now time.Time) (again time.Time) {
	t := win.mgr.Lookup(id)
	if t == nil {
		win.reopened(id, r.seq)
		return again
	}
	exited, _ := t.Session.Exited()
	front, prompt, open := win.frontOf(t), shellSeq(t) > r.seq, now.Sub(r.typed)
	// Claude takes a moment to start, and a shell may mark one prompt twice.
	back := prompt && (front == frontShell || front == frontUnknown) && open >= switchStill || front == frontShell && open >= switchQuitFor
	if exited || back {
		win.reopened(id, r.seq)
		return again
	}
	if open >= switchReopenFor {
		win.reopened(id, shellSeq(t))
		return again
	}
	for _, d := range []time.Duration{switchStill, switchQuitFor, switchReopenFor} {
		if open < d {
			return r.typed.Add(d)
		}
	}
	return again
}

// reopened ends that wait. A chat that no hook has named again stays restorable
// until the shell has prompted since seq.
func (win *window) reopened(id tabs.TabID, seq uint64) {
	r := win.accts.reopening[id]
	if r == nil {
		return
	}
	delete(win.accts.reopening, id)
	if win.restore != nil {
		win.restore.Launched(int(id), seq)
	}
	win.freeTab(id, r.target)
}

// beginSwitch acts once Claude is idle and nothing is typed: it tells Claude to
// quit, or at a bare prompt types the new setting at once.
func (win *window) beginSwitch(t *tabs.Tab, sw *accountSwitch, now time.Time) (again time.Time) {
	target, err := win.control.session(workerID(t.ID))
	if err != nil || target.owner.typing() {
		return again // the owner's next key draws a frame
	}
	st := win.accts.store
	if why := win.canSwitchHere(t); why != "" || !st.Has(sw.to) {
		win.dropSwitch(t.ID, sw)
		win.note(strings.TrimSpace("This tab stays on " + st.Name(sw.from) + ". " + why))
		return again
	}
	shell := win.frontOf(t) == frontShell
	if !shell {
		busy, at := win.claudeBusy(t, sw, target, now)
		if busy && !sw.noisy.IsZero() && now.Sub(sw.noisy) >= switchNoise {
			win.dropSwitch(t.ID, sw)
			win.note("This tab stays on " + st.Name(sw.from) + ". It keeps printing, so Kaze can't tell if Claude is done. Close Claude, then switch again.")
			return again
		}
		if busy {
			return at
		}
	}
	// A message on its way in holds this lock until its Enter is sent.
	if !target.send.TryLock() {
		return now.Add(switchPoll)
	}
	target.switching.Store(true)
	target.send.Unlock()
	sw.target = target
	a := win.agentOf(t.ID)
	line, err := accountLine(workspaces.KindOf(win.opt.Shell), st, sw.to)
	if err == nil && !shell {
		sw.line, err = win.reopenLine(line, a)
	}
	if err != nil {
		win.dropSwitch(t.ID, sw)
		win.note("Could not switch account: " + err.Error())
		return again
	}
	if shell {
		sw.line = line
		win.typeSwitch(t, sw, now, "New Claude chats in this tab use "+st.Name(sw.to)+".")
		return again
	}
	sw.closing, sw.due, sw.again, sw.prompts = true, now.Add(switchQuitFor), now.Add(switchAgain), shellSeq(t)
	if win.restore != nil { // quitting Kaze meanwhile must not lose the chat
		win.restore.Pending(int(t.ID), sessionstate.Entry{Agent: "claude", Session: a.session, Transcript: a.transcript, Cwd: a.cwd}, sw.prompts)
	}
	if !win.quitClaude(t, sw) {
		return again
	}
	win.redraw()
	return now.Add(switchPoll)
}

// quitClaude presses Ctrl+C twice: the first at an empty prompt asks for the second.
func (win *window) quitClaude(t *tabs.Tab, sw *accountSwitch) bool {
	s := t.Session
	err := submitControlKeys([]string{"ctrl+c", "ctrl+c"}, modes(s), func(b []byte) term.SubmitResult { return s.Submit(b) })
	if err != nil {
		win.stopSwitch(t, sw, "Could not close Claude: "+err.Error())
	}
	return err == nil
}

// finishSwitch waits until Claude has quit and the shell is at its prompt, then
// types the line that reopens the chat. It never types over anything else.
func (win *window) finishSwitch(t *tabs.Tab, sw *accountSwitch, now time.Time) (again time.Time) {
	front, prompt := win.frontOf(t), shellSeq(t) > sw.prompts
	if front == frontShell && sw.shellAt.IsZero() {
		sw.shellAt = now
	}
	// Not every shell marks every prompt; in front for a while is good enough.
	back := front == frontShell && (prompt || now.Sub(sw.shellAt) >= switchSettle && !win.runsHere(t)) || front == frontUnknown && prompt
	switch {
	case back:
		win.typeSwitch(t, sw, now, "Reopening this chat on "+win.accts.store.Name(sw.to)+".")
	case !now.Before(sw.due) && front == frontClaude:
		win.stopSwitch(t, sw, "Claude did not close, so this tab stays on "+win.accts.store.Name(sw.from)+". Close it, then switch again.")
	case !now.Before(sw.due):
		win.stopSwitch(t, sw, "The shell did not come back in time, so the chat was not reopened. It is saved: run claude --resume.")
	case front == frontClaude && !sw.again.IsZero() && !now.Before(sw.again):
		sw.again = time.Time{}
		if win.quitClaude(t, sw) {
			return now.Add(switchPoll)
		}
	default:
		return now.Add(switchPoll)
	}
	return again
}

// typeSwitch types the switch's line. Reopening a chat, it leaves the tab closed to
// messages from other tabs until that Claude reports in.
func (win *window) typeSwitch(t *tabs.Tab, sw *accountSwitch, now time.Time, done string) {
	win.readyAccount(sw.to)
	seq := shellSeq(t)
	if t.Session.Submit([]byte(sw.line+"\r")) != term.Accepted {
		win.stopSwitch(t, sw, "Could not type into this tab, so its account did not change.")
		return
	}
	win.accts.setShell(t.ID, sw.to)
	if sw.closing {
		if win.accts.reopening == nil {
			win.accts.reopening = map[tabs.TabID]*reopening{}
		}
		win.accts.reopening[t.ID] = &reopening{target: sw.target, typed: now, seq: seq}
		delete(win.accts.switches, t.ID)
	} else {
		win.dropSwitch(t.ID, sw)
	}
	win.captureRestore()
	win.publishControl()
	win.note(done)
}

func (win *window) stopSwitch(t *tabs.Tab, sw *accountSwitch, why string) {
	if win.restore != nil && sw.closing {
		win.restore.Launched(int(t.ID), shellSeq(t)) // the chat stays with the tab until the next prompt
	}
	win.dropSwitch(t.ID, sw)
	win.note(why)
}

// switchTyped stops a switch that is closing Claude when the owner types into the
// tab: Kaze's line must not mix with theirs. Call it before the input is sent.
func (win *window) switchTyped(t *tabs.Tab, p []byte) {
	sw := win.accts.switches[t.ID]
	if sw == nil || !sw.closing || quietReport(p) {
		return
	}
	win.stopSwitch(t, sw, "You typed while the account was changing, so Kaze stopped. The chat is saved: run claude --resume.")
}

// accountLine is the shell command that puts a shell on account id.
func accountLine(kind workspaces.ShellKind, st *accounts.Store, id string) (string, error) {
	const env = accounts.EnvVar
	if id == accounts.Main {
		if kind == workspaces.ShellPowerShell {
			return "Remove-Item Env:" + env + " -ErrorAction SilentlyContinue", nil
		}
		return "unset " + env, nil
	}
	dir, err := workspaces.QuoteArg(kind, st.Dir(id))
	if err != nil {
		return "", err
	}
	if kind == workspaces.ShellPowerShell {
		return "$env:" + env + " = " + dir, nil
	}
	return "export " + env + "=" + dir, nil
}

// reopenLine adds the command that reopens a's chat. A chat without a file yet
// has no messages: a new one is the same.
func (win *window) reopenLine(line string, a agentState) (string, error) {
	if a.transcript != "" {
		if _, err := os.Stat(a.transcript); os.IsNotExist(err) {
			return line + "; claude", nil
		}
	}
	resume, err := win.resumeLine(sessionstate.Entry{Agent: "claude", Session: a.session})
	return line + "; " + resume, err
}
