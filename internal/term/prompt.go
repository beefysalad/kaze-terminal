package term

import (
	"bytes"
	"sync/atomic"
)

// PromptSeq counts OSC 133;A marks, which shells with shell integration send
// as each prompt starts; a move means the shell is ready for a command. It needs
// no lock.
func (a *Applier) PromptSeq() uint64 { return a.promptSeq.Load() }

// isPromptStart matches "A" alone or followed by ";params" (e.g. "A;cl=m").
func isPromptStart(text []byte) bool {
	return len(text) > 0 && text[0] == 'A' && (len(text) == 1 || text[1] == ';')
}

// promptMarks is what the prompt marks say about the session's own shell.
type promptMarks struct {
	own     atomic.Bool   // a mark came while the shell was in front, so not from ssh or a nested shell
	entered atomic.Uint64 // the count of marks when the last line was sent
}

// Running says whether the shell still runs the last line sent to it, by anyone:
// no prompt was marked since. Only a shell known to mark its own prompts tells;
// for any other this is false.
func (s *Session) Running() bool {
	return s.marks.own.Load() && s.app.PromptSeq() == s.marks.entered.Load()
}

// endsLine says whether a shell runs something when it reads p. A bracketed paste
// and Alt+Enter only edit the line.
func endsLine(p []byte) bool {
	// IndexByte, not ContainsAny: a paste can be large.
	return p[0] != 0x1b && (bytes.IndexByte(p, '\r') >= 0 || bytes.IndexByte(p, '\n') >= 0)
}

// sawOutput looks at who printed new prompt marks, until one was the shell's own.
// seen is the count at the last look.
func (s *Session) sawOutput(seen uint64) uint64 {
	n := s.app.PromptSeq()
	if n != seen && !s.marks.own.Load() {
		if root := s.RootPID(); root != 0 && s.Foreground() == root {
			s.marks.own.Store(true)
		}
	}
	return n
}
