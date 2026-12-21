// Package yardtest checks a command-line tool that reports with yardarm the way an agent meets
// it.
//
// It runs the tool, plants one small slip at a time in a known-good call or in a file the tool
// reads, and holds every run to yardarm's rules: exit status 0, 1, 2 or 3; a last line that
// agrees with the exit status; lines of at most 200 bytes on stderr; a refusal that names the
// slip, or its place, in the first 200 bytes; and advice whose literal to write gives back the
// good result. The kinds of slip and the word lists are those of slipcatch, a tool that scores
// the error messages of command-line tools (its lists s7 v1 and j1 v1), so a tool that passes
// here should do well in slipcatch's checks of the same kinds. docs/slipcatch.md says what the
// two share and where they differ.
//
// Wrap the tool's run function, or a built program, in a Runner, and call the checks from a
// test:
//
//	func TestSlips(t *testing.T) {
//		tool := yardtest.Main(run) // func run(args []string, stdout, stderr io.Writer) int
//		o := yardtest.Options{JSON: "--json", Subcommand: "check", TakesValue: []string{"--max-bytes"}}
//		yardtest.CheckArgSlips(t, tool, []string{"check", "--max-bytes", "4096", "testdata/good.conf"}, o)
//
//		// CheckFileSlips rewrites the file it is given, so it gets a copy, in a temporary
//		// folder where its name stays short.
//		good, err := os.ReadFile("testdata/good.conf")
//		if err != nil {
//			t.Fatal(err)
//		}
//		t.Chdir(t.TempDir())
//		if err := os.WriteFile("good.conf", good, 0o644); err != nil {
//			t.Fatal(err)
//		}
//		yardtest.CheckFileSlips(t, tool, []string{"check", "good.conf"}, "good.conf", o)
//	}
//
// Each Check function reports one test error per problem, then logs one summary line that
// starts with "yardtest: ". Each has a Problems twin that returns the problems instead, for
// tests of the checks themselves.
//
// Every check runs the tool many times, and each of those runs twice (see Result). A tool that
// changes something as it runs, such as a file it writes, must start each run from the same
// state: wrap its run function in one that puts the state back first.
package yardtest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime/debug"
	"slices"
	"sync"
	"time"
)

// Result is what one call of a Runner saw. The tool ran twice: once with stdout and stderr
// apart, and once with both written to one stream, which is what an agent reads.
type Result struct {
	// Args are the arguments the tool was given, without the program's name.
	Args []string
	// Exit is the exit status of the run with stdout and stderr apart. It is -1 when the run
	// did not end by itself; Err then says why.
	Exit int
	// Stdout and Stderr are what the run with stdout and stderr apart wrote.
	Stdout, Stderr string
	// Merged is what the second run wrote, stdout and stderr in one stream in the order the
	// tool wrote them: the agent's view.
	Merged string
	// Unstable is empty when the two runs agreed. Otherwise it says how they differed: their
	// exit statuses, or the size of the merged output against stdout and stderr together.
	// RunProblems reports it.
	Unstable string
	// Err is set when the tool did not run or did not end by itself: a program that could not
	// start, a run killed at the time limit, a panic in the function given to Main.
	Err error
}

// Runner runs the tool under test with args, which do not include the program's name. The
// Runners of Main and Exec run the tool twice for each call, so a tool whose second run meets
// what its first run left behind (a file it wrote, say) reads as unstable: give such a tool a
// run function that puts the state back before it starts.
type Runner func(args []string) Result

// Main returns a Runner for a tool's run function: the function that main calls with
// os.Args[1:], os.Stdout and os.Stderr, and whose result it passes to os.Exit. Each call runs it
// twice, first with stdout and stderr apart, then with one writer for both. A panic in it is
// recovered: the Result has Exit -1, Err set and the panic and its stack on stderr.
func Main(main func(args []string, stdout, stderr io.Writer) int) Runner {
	return func(args []string) Result {
		r := Result{Args: slices.Clone(args)}
		var stdout, stderr lockedBuffer
		r.Exit, r.Err = callMain(main, args, &stdout, &stderr)
		r.Stdout, r.Stderr = stdout.String(), stderr.String()
		var merged lockedBuffer
		exit, err := callMain(main, args, &merged, &merged)
		r.Merged = merged.String()
		r.settle(exit, err)
		return r
	}
}

// callMain calls main with a copy of args, so that the second run gets them as the first did,
// and turns a panic into exit -1 and an error.
func callMain(main func(args []string, stdout, stderr io.Writer) int, args []string, stdout, stderr io.Writer) (exit int, err error) {
	defer func() {
		if v := recover(); v != nil {
			fmt.Fprintf(stderr, "panic: %v\n\n%s", v, debug.Stack())
			exit, err = -1, fmt.Errorf("the run function panicked: %v", v)
		}
	}()
	return main(slices.Clone(args), stdout, stderr), nil
}

// settle records the second, merged run: its error when the first had none, and how the two
// runs differed.
func (r *Result) settle(exit int, err error) {
	if r.Err == nil {
		r.Err = err
	}
	if r.Err != nil {
		return
	}
	switch apart := len(r.Stdout) + len(r.Stderr); {
	case exit != r.Exit:
		r.Unstable = fmt.Sprintf("the run with stdout and stderr apart exited %d, the merged run %d", r.Exit, exit)
	case len(r.Merged) != apart:
		r.Unstable = fmt.Sprintf("the merged run wrote %d bytes, the run with stdout and stderr apart %d (stdout %d, stderr %d)",
			len(r.Merged), apart, len(r.Stdout), len(r.Stderr))
	}
}

// lockedBuffer is a buffer that several goroutines of a tool may write at once.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// runLimit is the most time one run of a program may take. Tests of Exec make it shorter.
var runLimit = 20 * time.Second

// baseEnv is the environment every program run by Exec starts from, before HOME and TMPDIR.
var baseEnv = []string{"PATH=/usr/bin:/bin", "LC_ALL=C", "LANG=C", "TERM=dumb", "NO_COLOR=1"}

// Exec returns a Runner for the built program at path, for end-to-end tests. Each call runs it
// twice, as Main does: with stdout and stderr apart, then with one pipe for both, so that the
// merged output keeps the order in which the program wrote. The program runs in the test's
// working folder with nothing on stdin and a fixed small environment: PATH=/usr/bin:/bin,
// LC_ALL=C, LANG=C, TERM=dumb, NO_COLOR=1, and HOME and TMPDIR in a new temporary folder that is
// removed after the run. env adds "NAME=value" pairs to it; a pair given later wins. A run that
// takes more than 20 seconds is killed.
func Exec(path string, env ...string) Runner {
	env = slices.Clone(env)
	return func(args []string) Result {
		r := Result{Args: slices.Clone(args)}
		var stdout, stderr bytes.Buffer
		r.Exit, r.Err = execApart(path, args, env, &stdout, &stderr)
		r.Stdout, r.Stderr = stdout.String(), stderr.String()
		merged, exit, err := execMerged(path, args, env)
		r.Merged = merged
		r.settle(exit, err)
		return r
	}
}

// command makes the command for one run of the program, in a new temporary folder that cleanup
// removes.
func command(ctx context.Context, path string, args, env []string) (cmd *exec.Cmd, cleanup func(), err error) {
	home, err := os.MkdirTemp("", "yardtest-home-")
	if err != nil {
		return nil, nil, err
	}
	cmd = exec.CommandContext(ctx, path, args...)
	cmd.Env = append(append(slices.Clone(baseEnv), "HOME="+home, "TMPDIR="+home), env...)
	// A child of the program may keep a pipe open after the program ends; stop waiting for it.
	cmd.WaitDelay = time.Second
	return cmd, func() { os.RemoveAll(home) }, nil
}

// execApart runs the program once with stdout and stderr apart.
func execApart(path string, args, env []string, stdout, stderr io.Writer) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), runLimit)
	defer cancel()
	cmd, cleanup, err := command(ctx, path, args, env)
	if err != nil {
		return -1, err
	}
	defer cleanup()
	cmd.Stdout, cmd.Stderr = stdout, stderr
	return exitStatus(ctx, cmd.Run())
}

// execMerged runs the program once with one pipe as both stdout and stderr, so that the program
// itself decides the order of what it writes.
func execMerged(path string, args, env []string) (string, int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), runLimit)
	defer cancel()
	cmd, cleanup, err := command(ctx, path, args, env)
	if err != nil {
		return "", -1, err
	}
	defer cleanup()
	pr, pw, err := os.Pipe()
	if err != nil {
		return "", -1, err
	}
	defer pr.Close()
	cmd.Stdout, cmd.Stderr = pw, pw
	err = cmd.Start()
	pw.Close() // the program has its own copy
	if err != nil {
		return "", -1, err
	}
	var out bytes.Buffer
	read := make(chan struct{})
	go func() {
		io.Copy(&out, pr)
		close(read)
	}()
	err = cmd.Wait()
	select {
	case <-read:
	case <-time.After(time.Second):
		pr.Close() // a child of the program still holds the pipe
		<-read
	}
	exit, err := exitStatus(ctx, err)
	return out.String(), exit, err
}

// exitStatus returns the exit status of a run that ended with err, and an error when the run did
// not end by itself.
func exitStatus(ctx context.Context, err error) (int, error) {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return -1, fmt.Errorf("the program was killed after %v", runLimit)
	}
	if err == nil {
		return 0, nil
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() >= 0 {
		return ee.ExitCode(), nil
	}
	return -1, err
}
