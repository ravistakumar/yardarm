package yardtest

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestMainRunsTwice(t *testing.T) {
	var seen [][]string
	run := Main(func(args []string, stdout, stderr io.Writer) int {
		seen = append(seen, slices.Clone(args))
		args[0] = "changed" // a tool may change its arguments; the second run must not see it
		fmt.Fprintln(stdout, "one")
		fmt.Fprintln(stderr, "two")
		fmt.Fprintln(stdout, "three")
		return 1
	})
	args := []string{"check", "a.conf"}
	r := run(args)
	if r.Exit != 1 || r.Stdout != "one\nthree\n" || r.Stderr != "two\n" || r.Merged != "one\ntwo\nthree\n" || r.Unstable != "" || r.Err != nil {
		t.Errorf("Result = %+v", r)
	}
	if !slices.Equal(args, []string{"check", "a.conf"}) || !slices.Equal(r.Args, args) {
		t.Errorf("args = %q, Result.Args = %q", args, r.Args)
	}
	if len(seen) != 2 || !slices.Equal(seen[0], args) || !slices.Equal(seen[1], args) {
		t.Errorf("the function saw %q", seen)
	}
}

func TestMainConcurrentWrites(t *testing.T) {
	r := Main(func(args []string, stdout, stderr io.Writer) int {
		var wg sync.WaitGroup
		for i := range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				w := stdout
				if i%2 == 0 {
					w = stderr
				}
				fmt.Fprintln(w, "line")
			}()
		}
		wg.Wait()
		return 0
	})(nil)
	if len(r.Merged) != 8*len("line\n") || r.Unstable != "" {
		t.Errorf("Result = %+v", r)
	}
}

func TestMainUnstableAndPanic(t *testing.T) {
	calls := 0
	r := Main(func(args []string, stdout, stderr io.Writer) int {
		calls++
		return calls
	})(nil)
	if r.Unstable != "the run with stdout and stderr apart exited 1, the merged run 2" {
		t.Errorf("Unstable = %q", r.Unstable)
	}
	r = Main(func(args []string, stdout, stderr io.Writer) int {
		calls++
		fmt.Fprint(stdout, strings.Repeat("x", calls))
		return 0
	})(nil)
	if r.Unstable != "the merged run wrote 4 bytes, the run with stdout and stderr apart 3 (stdout 3, stderr 0)" {
		t.Errorf("Unstable = %q", r.Unstable)
	}
	r = Main(func(args []string, stdout, stderr io.Writer) int {
		fmt.Fprintln(stdout, "before")
		panic("boom")
	})(nil)
	if r.Exit != -1 || r.Err == nil || r.Err.Error() != "the run function panicked: boom" || !strings.Contains(r.Stderr, "panic: boom") || r.Unstable != "" {
		t.Errorf("Result = %+v", r)
	}
}

// tinySource is a program for the tests of Exec. Each argument is an action: "out:TEXT" and
// "err:TEXT" write TEXT on stdout or stderr, "env:NAME" writes the variable's value on stdout,
// "sleep:MS" sleeps, "exit:N" exits with status N.
const tinySource = `package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

func main() {
	for _, a := range os.Args[1:] {
		kind, text, _ := strings.Cut(a, ":")
		n, _ := strconv.Atoi(text)
		switch kind {
		case "out":
			fmt.Fprintln(os.Stdout, text)
		case "err":
			fmt.Fprintln(os.Stderr, text)
		case "env":
			fmt.Fprintln(os.Stdout, os.Getenv(text))
		case "sleep":
			time.Sleep(time.Duration(n) * time.Millisecond)
		case "exit":
			os.Exit(n)
		}
	}
}
`

// buildTiny builds tinySource into a temporary folder and returns the program's path. It skips
// the test when the go command is not there to build it.
func buildTiny(t *testing.T) string {
	t.Helper()
	goCmd, err := exec.LookPath("go")
	if err != nil {
		t.Skipf("the go command is not on PATH, so the test program cannot be built: %v", err)
	}
	dir := t.TempDir()
	for name, text := range map[string]string{"main.go": tinySource, "go.mod": "module tiny\n\ngo 1.21\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	bin := filepath.Join(dir, "tiny")
	cmd := exec.Command(goCmd, "build", "-o", bin, ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local", "GOWORK=off", "GOFLAGS=")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build of the test program: %v\n%s", err, out)
	}
	return bin
}

func TestExec(t *testing.T) {
	bin := buildTiny(t)
	run := Exec(bin, "EXTRA=yes", "LANG=en_US.UTF-8")

	r := run([]string{"out:1", "err:2", "out:3", "err:4", "exit:1"})
	if r.Exit != 1 || r.Stdout != "1\n3\n" || r.Stderr != "2\n4\n" || r.Unstable != "" || r.Err != nil {
		t.Errorf("Result = %+v", r)
	}
	if r.Merged != "1\n2\n3\n4\n" {
		t.Errorf("Merged = %q; want the program's own order", r.Merged)
	}

	r = run([]string{"env:PATH", "env:LC_ALL", "env:LANG", "env:TERM", "env:NO_COLOR", "env:EXTRA", "env:HOME", "env:TMPDIR"})
	lines := strings.Split(strings.TrimSuffix(r.Stdout, "\n"), "\n")
	if r.Exit != 0 || len(lines) != 8 {
		t.Fatalf("Result = %+v", r)
	}
	want := []string{"/usr/bin:/bin", "C", "en_US.UTF-8", "dumb", "1", "yes"}
	if !slices.Equal(lines[:6], want) {
		t.Errorf("environment = %q, want %q", lines[:6], want)
	}
	home := lines[6]
	if home == "" || home != lines[7] || home == os.Getenv("HOME") || !strings.HasPrefix(home, os.TempDir()) {
		t.Errorf("HOME = %q, TMPDIR = %q; want one new folder in %s", home, lines[7], os.TempDir())
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Errorf("the run's folder %s is still there: %v", home, err)
	}

	r = Exec(bin, "PATH=/elsewhere")([]string{"env:PATH"})
	if r.Stdout != "/elsewhere\n" {
		t.Errorf("env did not set PATH: %q", r.Stdout)
	}
}

func TestExecFailures(t *testing.T) {
	bin := buildTiny(t)
	defer func(old time.Duration) { runLimit = old }(runLimit)
	runLimit = 300 * time.Millisecond
	r := Exec(bin)([]string{"out:start", "sleep:5000"})
	if r.Exit != -1 || r.Err == nil || !strings.Contains(r.Err.Error(), "killed after 300ms") {
		t.Errorf("Result = %+v", r)
	}
	wantProblem(t, RunProblems(r), "the run failed: the program was killed after 300ms")

	r = Exec(filepath.Join(t.TempDir(), "missing"))(nil)
	if r.Exit != -1 || r.Err == nil {
		t.Errorf("Result = %+v", r)
	}
	wantProblem(t, RunProblems(r), "the run failed:")
}
