package config

import (
	"os"
	"strings"
	"testing"
)

func TestLoadMotion(t *testing.T) {
	if got := Default().Motion; got != "full" {
		t.Fatalf("default motion %q, want full", got)
	}
	for _, c := range []struct {
		src, want string
		warns     int
	}{
		{"", "full", 0},
		{"motion = \"full\"\n", "full", 0},
		{"motion = \"off\"\n", "off", 0},
		{"motion = \"slow\"\n", "full", 1},
		{"motion = false\n", "full", 1},
	} {
		cfg, warns, err := Load(write(t, c.src))
		if err != nil || cfg.Motion != c.want || len(warns) != c.warns {
			t.Fatalf("%q: motion %q warns %v err %v", c.src, cfg.Motion, warns, err)
		}
		if c.warns == 1 && !strings.HasPrefix(warns[0], "motion must be one of full, off") {
			t.Fatalf("%q: warning %q", c.src, warns[0])
		}
	}
}

func TestSetMotionKeepsTheRest(t *testing.T) {
	src := "# mine\nmotion = \"full\" # glide\nanimate_status = true\n\n[colors]\nbg = \"#101010\"\n"
	p := write(t, src)
	if err := Set(p, "motion", "off"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(p)
	if want := strings.Replace(src, `"full"`, `"off"`, 1); err != nil || string(got) != want {
		t.Fatalf("err %v, file:\n%s", err, got)
	}
	cfg, warns, err := Load(p)
	if err != nil || len(warns) != 0 || cfg.Motion != "off" {
		t.Fatalf("motion %q warns %v err %v", cfg.Motion, warns, err)
	}
}
