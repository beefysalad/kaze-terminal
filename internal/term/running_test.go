package term_test

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/beefysalad/kaze-terminal/internal/term"
)

type frontPTY struct {
	*fakePTY
	front atomic.Int64
}

func (p *frontPTY) RootPID() int    { return 7 }
func (p *frontPTY) Foreground() int { return int(p.front.Load()) }

func TestRunningGoesByTheShellsOwnMarks(t *testing.T) {
	p := &frontPTY{fakePTY: newFake()}
	p.front.Store(7)
	s := term.NewSession(p, 80, 24, nil)
	defer s.Close()
	mark := func() {
		t.Helper()
		was := s.OutputSeq()
		go p.outW.Write([]byte("\x1b]133;A\x07"))
		for end := time.Now().Add(3 * time.Second); s.OutputSeq() == was; time.Sleep(time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal("the mark never arrived")
			}
		}
	}
	want := func(when string, running bool) {
		t.Helper()
		if s.Running() != running {
			t.Fatalf("%s: running %v", when, !running)
		}
	}
	send := func(in string) {
		t.Helper()
		if s.Submit([]byte(in)) != term.Accepted {
			t.Fatal("not accepted")
		}
	}
	send("\r")
	want("no mark yet", false)
	p.front.Store(9) // ssh
	mark()
	send("\r")
	want("only a foreign mark", false)
	p.front.Store(7)
	mark()
	want("at a prompt", false)
	for _, in := range []string{"y", "\x1b[200~a\r\nb\x1b[201~", "\x1b\r"} {
		send(in)
		want("nothing was run", false)
	}
	for _, in := range []string{"\r", "\n", "source x\r", "a\rb"} {
		send(in)
		want("after a line", true)
		mark()
		want("back at a prompt", false)
	}
}
