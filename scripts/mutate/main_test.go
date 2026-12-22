package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestMutationEditsOneMatchAndUndoRestoresTheFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "site.css")
	original := "a { x: 1; }\n"
	must(t, os.WriteFile(file, []byte(original), 0o644))
	m := mutant{name: "x", file: file, find: "x: 1;", replace: "x: 2;"}

	mutated, undo, err := mutation(m)
	if err != nil {
		t.Fatalf("mutation(%q) error = %v, want nil", m.find, err)
	}
	if got, want := string(mutated), "a { x: 2; }\n"; got != want {
		t.Errorf("mutation(%q) content = %q, want %q", m.find, got, want)
	}
	must(t, os.WriteFile(file, mutated, 0o644))
	must(t, undo())
	if got, err := os.ReadFile(file); err != nil || string(got) != original {
		t.Errorf("after undo, the file is %q (err %v), want %q", got, err, original)
	}
}

func TestMutationRejectsTextThatDoesNotMatchOnce(t *testing.T) {
	for _, tc := range []struct{ name, src string }{
		{"no match", "a { y: 1; }\n"},
		{"two matches", "a { x: 1; } b { x: 1; }\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "site.css")
			must(t, os.WriteFile(file, []byte(tc.src), 0o644))
			m := mutant{name: tc.name, file: file, find: "x: 1;", replace: "x: 2;"}
			if _, _, err := mutation(m); err == nil {
				t.Errorf("mutation(%q) on %q error = nil, want an error", m.find, tc.src)
			}
		})
	}
}

func TestFailedMatchesOnlyTheNamedTest(t *testing.T) {
	for _, tc := range []struct {
		out  string
		want bool
	}{
		{"--- FAIL: TestLinks (0.07s)", true},
		{"--- FAIL: TestLinksExtra (0.07s)", false},
		{"    --- FAIL: TestLinks/fragments (0.01s)", false},
		{"FAIL rednafi.com/tests [build failed]", false},
	} {
		if got := failed(tc.out, "TestLinks"); got != tc.want {
			t.Errorf("failed(%q, TestLinks) = %t, want %t", tc.out, got, tc.want)
		}
	}
}

func TestMutationCreatesAndRemovesANewFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "_headers")
	m := mutant{name: "new file", file: file, replace: "X-Robots-Tag: noindex\n"}
	mutated, undo, err := mutation(m)
	if err != nil {
		t.Fatalf("mutation(%q) error = %v, want nil", file, err)
	}
	if string(mutated) != m.replace {
		t.Errorf("mutation(%q) content = %q, want %q", file, mutated, m.replace)
	}
	must(t, os.WriteFile(file, mutated, 0o644))
	must(t, undo())
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("after undo, os.Stat(%q) error = %v, want not exist", file, err)
	}

	must(t, os.WriteFile(file, []byte("kept\n"), 0o644))
	if _, _, err := mutation(m); err == nil {
		t.Errorf("mutation(%q) on an existing file error = nil, want an error", file)
	}
}

func TestCopyRepoTakesTheWorkingTreeAsItIs(t *testing.T) {
	repo, dir := t.TempDir(), t.TempDir()
	t.Chdir(repo)
	write := func(file, content string) {
		must(t, os.WriteFile(filepath.Join(repo, file), []byte(content), 0o644))
	}
	write(".gitignore", "public\n")
	write("edited.css", "committed\n")
	write("deleted.css", "committed\n")
	for _, args := range [][]string{
		{"init", "--quiet"}, {"add", "--all"},
		{"-c", "user.name=t", "-c", "user.email=t@localhost", "-c", "commit.gpgsign=false",
			"commit", "--quiet", "--no-verify", "-m", "first"},
	} {
		must(t, exec.Command("git", args...).Run())
	}
	write("edited.css", "uncommitted\n")
	write("new.css", "untracked\n")
	write("public", "ignored\n")
	must(t, os.Remove("deleted.css"))

	must(t, copyRepo(context.Background(), dir))

	for file, want := range map[string]string{
		"edited.css": "uncommitted\n", "new.css": "untracked\n",
	} {
		got, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil || string(got) != want {
			t.Errorf("the copy of %s is %q (err %v), want %q", file, got, err, want)
		}
	}
	for _, file := range []string{"deleted.css", "public"} {
		if _, err := os.Stat(filepath.Join(dir, file)); !os.IsNotExist(err) {
			t.Errorf("the copy has %s (err %v), want it left out", file, err)
		}
	}
}

func TestStoppedRunLeavesNoProcess(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	pidFile := filepath.Join(t.TempDir(), "pid")
	done := make(chan struct{})
	go func() {
		defer close(done)
		run(ctx, []string{"sh", "-c", "sleep 60 & echo $! > " + pidFile + "; wait"})
	}()

	var grandchild int
	for deadline := time.Now().Add(5 * time.Second); grandchild == 0; {
		if time.Now().After(deadline) {
			t.Fatal("the command never started its child")
		}
		time.Sleep(10 * time.Millisecond)
		content, _ := os.ReadFile(pidFile)
		grandchild, _ = strconv.Atoi(strings.TrimSpace(string(content)))
	}
	cancel()
	<-done

	// A killed process stays visible until init reaps it.
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if syscall.Kill(grandchild, 0) != nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("process %d outlived the stopped run", grandchild)
		}
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
