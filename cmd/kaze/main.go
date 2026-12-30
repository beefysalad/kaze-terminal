// Command kaze is a lightweight terminal with tabs.
package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"gioui.org/app"
	"gioui.org/unit"

	"github.com/beefysalad/kaze-terminal/internal/bench"
	"github.com/beefysalad/kaze-terminal/internal/codexlaunch"
	"github.com/beefysalad/kaze-terminal/internal/config"
	"github.com/beefysalad/kaze-terminal/internal/profiles"
	"github.com/beefysalad/kaze-terminal/internal/ptyx"
	"github.com/beefysalad/kaze-terminal/internal/ui"
	"github.com/beefysalad/kaze-terminal/internal/version"
)

// r is set at link time (-X main.r=...) only to give a rebuild a new hash when
// Smart App Control blocks a fresh binary.
var r string

func main() {
	_ = r
	if handled, code := codexlaunch.Dispatch(os.Args, os.Environ(), os.Stderr); handled {
		os.Exit(code)
	}
	if len(os.Args) > 1 && os.Args[1] == "--version" {
		fmt.Println(version.Text()) // before any window code
		os.Exit(0)
	}
	if len(os.Args) > 1 && os.Args[1] == "notify" {
		os.Exit(runNotifyOutput(os.Args[2:], stdinForNotify(), os.Getenv, os.Stdout)) // before any window code
	}
	if len(os.Args) > 1 && os.Args[1] == "statusline" {
		os.Exit(runStatusline(stdinForNotify(), os.Stdout, os.Getenv, time.Now()))
	}
	if handled, code := dispatchControl(os.Args[1:], os.Getenv, os.Stdin, os.Stdout, os.Stderr); handled {
		os.Exit(code) // before any window code
	}
	wsName, code := workspaceArg(os.Args[1:], os.Stderr)
	if code != 0 {
		os.Exit(code) // before any window
	}
	rec := bench.FromEnv(os.Getenv) // nil, and free, unless KAZE_BENCH is set
	path := config.Path()
	var registry *profiles.Registry

	if rec == nil && path != "" {
		var err error
		registry, err = profiles.Open(path)
		if err != nil {
			reportFatal(fmt.Errorf("cannot open profiles: %w", err))
			return
		}
		path = registry.Path(registry.Last())
	}
	cfg, warns := loadConfigAt(path)

	shell := cfg.Shell
	if len(shell) == 0 {
		shell = ptyx.DefaultShell()
	}
	shell = ptyx.Resolve(shell) // once, so opening a tab never searches PATH
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	var launcher *codexlaunch.Launcher
	var shellEnv func([]string) []string
	if rec == nil {
		go codexlaunch.SweepStale()
		exe, e := os.Executable()
		if e == nil {
			launcher, e = codexlaunch.New(exe)
		}
		if e != nil {
			warns = append(warns, "Codex tab isolation is unavailable: "+e.Error()+". Start Codex with --no-daemon.")
		} else {
			shellEnv = launcher.Env
			if len(shell) > 0 && codexlaunch.IsZsh(shell[0]) {
				if e := launcher.PrepareZsh(); e != nil {
					warns = append(warns, "Codex tab isolation may be bypassed by your zsh startup files: "+e.Error())
				}
			}
		}
	}
	go func() {
		shellsReleased := true
		opt := ui.Options{Config: cfg, Warnings: warns, Shell: shell, Dir: home, Bench: rec, Workspace: wsName, ShellEnv: shellEnv, ShellsClosed: func(released bool) { shellsReleased = shellsReleased && released }}
		var err error
		if registry != nil {
			err = ui.RunProfiles(registry, opt)
		} else {
			w := new(app.Window)
			w.Option(app.Title("kaze"), app.Size(unit.Dp(1100), unit.Dp(720)), app.MinSize(unit.Dp(480), unit.Dp(320)), app.Decorated(false))
			err = ui.Run(w, opt)
		}
		// os.Exit skips defers. Remove only this run's directory, after every
		// PTY has released it; a timed-out ConPTY keeps its private launcher.
		if launcher != nil && shellsReleased {
			if e := launcher.Close(); e != nil {
				fmt.Fprintln(os.Stderr, e)
			}
		}
		if err != nil {
			reportFatal(err)
			os.Exit(1)
		}
		os.Exit(0)
	}()
	app.Main()
}

// loadConfig never fails: a broken file gives defaults and says so in the first tab.
func loadConfig() (config.Config, []string) {
	return loadConfigAt(config.Path())
}
func loadConfigAt(path string) (config.Config, []string) {
	if path == "" {
		return config.Default(), nil
	}
	cfg, warns, err := config.Load(path)
	if err != nil {
		return config.Default(), append(warns, err.Error()+"; using defaults")
	}
	return cfg, warns
}

// workspaceArg reads --workspace <name> (or --workspace=<name>). A missing name
// is an error on stderr and exit code 2; other arguments are left alone.
func workspaceArg(args []string, stderr io.Writer) (name string, code int) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--workspace":
			if i+1 < len(args) {
				name = args[i+1]
			}
		case strings.HasPrefix(a, "--workspace="):
			name = strings.TrimPrefix(a, "--workspace=")
		default:
			continue
		}
		if strings.TrimSpace(name) == "" || strings.HasPrefix(name, "--") {
			fmt.Fprintln(stderr, `kaze: --workspace needs a workspace name, like kaze --workspace "My project"`)
			return "", 2
		}
		return name, 0
	}
	return "", 0
}
