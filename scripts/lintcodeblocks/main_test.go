package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestFixReplacesTabsInContentMarkdownOnly(t *testing.T) {
	site := t.TempDir()
	mustWrite(t, filepath.Join(site, "content", "go", "post.md"),
		"```go\nfunc main() {\n\tprintln(1)\n}\n```\n")
	mustWrite(t, filepath.Join(site, "content", "notes.txt"), "\tkept\n")

	if out, err := runTool(t, site); err != nil {
		t.Fatalf("lintcodeblocks error = %v, want nil; output:\n%s", err, out)
	}

	for file, want := range map[string]string{
		"content/go/post.md": "```go\nfunc main() {\n    println(1)\n}\n```\n",
		"content/notes.txt":  "\tkept\n",
	} {
		if got := mustRead(t, filepath.Join(site, file)); got != want {
			t.Errorf("after lintcodeblocks, %s is %q, want %q", file, got, want)
		}
	}
}

func TestCheckFailsOnlyWhenMarkdownHasTabs(t *testing.T) {
	for _, tc := range []struct {
		name, post string
		wantErr    bool
	}{
		{"spaces pass", "    code\n", false},
		{"a tab fails", "\tcode\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			site := t.TempDir()
			post := filepath.Join(site, "content", "go", "post.md")
			mustWrite(t, post, tc.post)

			out, err := runTool(t, site, "--check")
			if (err != nil) != tc.wantErr {
				t.Errorf("lintcodeblocks --check error = %v, want error %t; output:\n%s",
					err, tc.wantErr, out)
			}
			if got := mustRead(t, post); got != tc.post {
				t.Errorf("--check changed the post to %q, want it untouched", got)
			}
		})
	}
}

// runTool builds this command and runs it with args in dir, as make lint does
// from the repository root.
func runTool(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "lintcodeblocks")
	build := exec.Command("go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// mustWrite writes content to path, creating its directory.
func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}
