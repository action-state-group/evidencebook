package testtmp_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/action-state-group/evidencebook/capsulectl/internal/testtmp"
)

const (
	childEnv = "TESTTMP_CHILD"
	readyEnv = "TESTTMP_READY"
	// prefix is shared by the child's folders and the sentinel the parent
	// makes: only the former may be removed.
	prefix = "testtmp-check-"
)

// TestMain is the parent's, and the child's when childEnv names a scenario:
// the child makes a folder, says it is ready, and ends as the scenario says.
func TestMain(m *testing.M) {
	scenario := os.Getenv(childEnv)
	if scenario == "" {
		os.Exit(m.Run())
	}
	os.Exit(testtmp.Run(childMain(scenario)))
}

type childMain string

func (c childMain) Run() int {
	dir, err := testtmp.MkdirTemp(prefix)
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "x"), []byte("x"), 0o600); err != nil {
		panic(err)
	}
	// What t.TempDir does: a folder made through os.MkdirTemp, which lands
	// inside the suite's folder because Run pointed TMPDIR there.
	if _, err := os.MkdirTemp("", "stray-"); err != nil {
		panic(err)
	}
	switch c {
	case "ok":
		return 0
	case "fail":
		return 3
	case "hook":
		// A process outside Exec writing into the folder: the hook stops it
		// before the folder goes, and a withdrawn hook never runs.
		withdrawn := testtmp.OnCleanup(func() { panic("a withdrawn hook ran") })
		withdrawn()
		testtmp.OnCleanup(func() {
			if _, err := os.Stat(dir); err != nil {
				panic("the folder was removed before the hook ran")
			}
			if err := os.WriteFile(os.Getenv(readyEnv), []byte("hook ran"), 0o600); err != nil {
				panic(err)
			}
		})
		return 0
	case "late":
		testtmp.Cleanup()
		if _, err := testtmp.MkdirTemp(prefix); err == nil {
			return 9
		}
		if _, err := testtmp.Exec("true"); err == nil {
			return 8
		}
		return 0
	case "execret":
		// The run ends as soon as the killed command returns, while the signal
		// handler is still removing a large folder: the exit must wait for it.
		for i := range 3000 {
			if err := os.WriteFile(filepath.Join(dir, fmt.Sprint("f", i)), nil, 0o600); err != nil {
				panic(err)
			}
		}
		finished := make(chan struct{})
		go func() { _, _ = testtmp.Exec("sleep", "60"); close(finished) }()
		time.Sleep(200 * time.Millisecond)
		ready()
		<-finished
		return 1
	case "wait":
		ready()
		select {}
	case "exec":
		// A command that outlives the test: Cleanup kills and awaits it.
		go func() { _, _ = testtmp.Exec("sleep", "60") }()
		time.Sleep(200 * time.Millisecond) // let the command start
		ready()
		select {}
	}
	panic("unknown scenario " + string(c))
}

// ready tells the parent the folder exists.
func ready() {
	if err := os.WriteFile(os.Getenv(readyEnv), nil, 0o600); err != nil {
		panic(err)
	}
}

// runChild starts the test binary as the scenario's child in a private
// TMPDIR holding one sentinel folder with the child's prefix, and returns the
// TMPDIR, the file the child writes when ready, the child and its stderr.
func runChild(t *testing.T, scenario string, env ...string) (string, string, *exec.Cmd, *strings.Builder) {
	t.Helper()
	tmp := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(tmp, prefix+"sentinel"), 0o700))
	cmd := exec.Command(os.Args[0])
	readyFile := filepath.Join(t.TempDir(), "ready")
	var inherited []string
	for _, kv := range os.Environ() { // the child keeps its folder only when the scenario says
		if !strings.HasPrefix(kv, testtmp.KeepEnv+"=") {
			inherited = append(inherited, kv)
		}
	}
	cmd.Env = append(inherited, append(env, childEnv+"="+scenario, "TMPDIR="+tmp, readyEnv+"="+readyFile)...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	return tmp, readyFile, cmd, &stderr
}

// left lists what the child left in the private TMPDIR.
func left(t *testing.T, tmp string) []string {
	t.Helper()
	entries, err := os.ReadDir(tmp)
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode()
	}
	return -1
}

func TestAFinishedRunRemovesItsFolderAndKeepsOthers(t *testing.T) {
	for scenario, want := range map[string]int{"ok": 0, "fail": 3} {
		t.Run(scenario, func(t *testing.T) {
			tmp, _, cmd, stderr := runChild(t, scenario)
			err := cmd.Run()
			require.Equal(t, want, exitCode(err), stderr.String())
			require.Equal(t, []string{prefix + "sentinel"}, left(t, tmp))
		})
	}
}

func TestASignalRemovesItsFolderAndKeepsOthers(t *testing.T) {
	for _, tc := range []struct {
		scenario string
		sig      syscall.Signal
		code     int
	}{
		{"wait", syscall.SIGINT, 130},
		{"wait", syscall.SIGTERM, 143},
		{"exec", syscall.SIGINT, 130},   // the running command is killed and awaited first
		{"execret", syscall.SIGINT, -1}, // 130, or 1 if the run ends first: either way the folder is gone
	} {
		t.Run(tc.scenario+"/"+tc.sig.String(), func(t *testing.T) {
			tmp, readyFile, cmd, stderr := runChild(t, tc.scenario)
			require.NoError(t, cmd.Start())
			require.Eventually(t, func() bool {
				_, err := os.Stat(readyFile)
				return err == nil
			}, 20*time.Second, 20*time.Millisecond, stderr.String())
			require.NoError(t, cmd.Process.Signal(tc.sig))
			// The command is `sleep 60`: a run that ends sooner killed it.
			waited := make(chan error, 1)
			go func() { waited <- cmd.Wait() }()
			var code int
			select {
			case err := <-waited:
				code = exitCode(err)
			case <-time.After(30 * time.Second):
				_ = cmd.Process.Kill()
				t.Fatalf("the run did not end within 30s of the signal: %s", stderr.String())
			}
			if tc.code == -1 {
				require.Contains(t, []int{130, 1}, code, stderr.String())
			} else {
				require.Equal(t, tc.code, code, stderr.String())
			}
			require.Equal(t, []string{prefix + "sentinel"}, left(t, tmp))
		})
	}
}

func TestKeepOnRequestKeepsTheFolderAndPrintsItsPath(t *testing.T) {
	tmp, _, cmd, stderr := runChild(t, "ok", testtmp.KeepEnv+"=1")
	require.NoError(t, cmd.Run(), stderr.String())
	names := left(t, tmp) // the sentinel and the suite's folder, with the stray inside it
	require.Len(t, names, 2, names)
	for _, name := range names {
		if name != prefix+"sentinel" {
			require.Contains(t, stderr.String(), "kept "+filepath.Join(tmp, name))
		}
	}
}

func TestAHookRunsBeforeTheFolderIsRemoved(t *testing.T) {
	tmp, readyFile, cmd, stderr := runChild(t, "hook")
	require.NoError(t, cmd.Run(), stderr.String())
	got, err := os.ReadFile(readyFile)
	require.NoError(t, err, stderr.String())
	require.Equal(t, "hook ran", string(got))
	require.Equal(t, []string{prefix + "sentinel"}, left(t, tmp))
}

func TestAFolderCannotBeMadeAfterCleanup(t *testing.T) {
	// Run in the child: Cleanup is once per process.
	tmp, _, cmd, stderr := runChild(t, "late")
	require.NoError(t, cmd.Run(), stderr.String())
	require.Equal(t, []string{prefix + "sentinel"}, left(t, tmp))
}
