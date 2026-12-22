package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestUploadPutsTheImageUnderItsPost(t *testing.T) {
	jpeg := string(append([]byte{0xff, 0xd8, 0xff, 0xe0}, make([]byte, 512)...))
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="1" height="1"></svg>`
	for _, tc := range []struct {
		name, post, front, source, image string
		wantKey, wantType                string
	}{
		{"a post keyed by its file name", "content/go/my_post.md", "", "shot.bin", jpeg,
			`go/my-post/flow-diagram-[0-9a-f]{12}\.jpg`, "image/jpeg"},
		{"a post keyed by its slug", "content/python/sluggy.md", "slug: custom-slug\n",
			"shot.jpg", jpeg, `python/custom-slug/flow-diagram-[0-9a-f]{12}\.jpg`,
			"image/jpeg"},
		{"a note keyed by its month", "content/shards/2026/06/note_one.md", "",
			"shot.svg", svg, `shards/2026/06/note-one/flow-diagram-[0-9a-f]{12}\.svg`,
			"image/svg+xml; charset=utf-8"},
		{"the about page", "hugo.yaml", "", "shot.jpg", jpeg,
			`about/flow-diagram-[0-9a-f]{12}\.jpg`, "image/jpeg"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			mustWrite(t, tc.post, "---\ntitle: \"T\"\n"+tc.front+"---\nBody.\n")
			mustWrite(t, tc.source, tc.image)

			args := fakeWrangler(t)
			err := uploadPostImage(defaultPublicBase, "blog", args.command, tc.post,
				tc.source, "Flow Diagram")
			if err != nil {
				t.Fatalf("upload for %s error = %v, want nil", tc.post, err)
			}

			got := args.read(t)
			wantKey := regexp.MustCompile("^blog/" + tc.wantKey + "$")
			if !wantKey.MatchString(got["put"]) {
				t.Errorf("upload for %s puts %q, want blog/%s", tc.post, got["put"],
					tc.wantKey)
			}
			if got["--content-type"] != tc.wantType {
				t.Errorf("upload for %s sends --content-type %q, want %q",
					tc.post, got["--content-type"], tc.wantType)
			}
			if got["--cache-control"] != immutableCache {
				t.Errorf("upload for %s sends --cache-control %q, want %q",
					tc.post, got["--cache-control"], immutableCache)
			}
		})
	}
}

func TestUploadRejectsASnakeCaseName(t *testing.T) {
	t.Chdir(t.TempDir())
	mustWrite(t, "content/go/post.md", "---\ntitle: \"T\"\n---\nBody.\n")
	mustWrite(t, "shot.jpg", "\xff\xd8\xff\xe0")
	args := fakeWrangler(t)

	err := uploadPostImage(defaultPublicBase, "blog", args.command, "content/go/post.md",
		"shot.jpg", "flow_diagram")
	if err == nil {
		t.Error("upload named flow_diagram error = nil, want an error")
	}
	if _, statErr := os.Stat(args.file); statErr == nil {
		t.Error("upload named flow_diagram ran wrangler, want nothing uploaded")
	}
}

func TestCheckRejectsNonCanonicalMedia(t *testing.T) {
	t.Chdir(t.TempDir())
	good := "https://blob.rednafi.com/go/post/img-abc.png"
	underscore := "https://blob.rednafi.com/python/under_score/img.png"
	mustWrite(t, "hugo.yaml", "image: "+good+"\n")
	mustWrite(t, "content/go/post.md", "![a]("+good+")\n\n[b]: "+underscore+` "t"`+"\n")
	err := checkCanonicalMedia()
	if err == nil || !strings.Contains(err.Error(), underscore) {
		t.Errorf("check with an underscore URL error = %v, want it to name %s",
			err, underscore)
	}

	mustWrite(t, "content/go/post.md", "![a]("+good+")\n")
	mustWrite(t, "static/images/local.png", "png")
	err = checkCanonicalMedia()
	if err == nil || !strings.Contains(err.Error(), "static/images/local.png") {
		t.Errorf("check with a committed image error = %v, want it to name the image", err)
	}

	must(t, os.Remove("static/images/local.png"))
	if err := checkCanonicalMedia(); err != nil {
		t.Errorf("check of canonical media error = %v, want nil", err)
	}
}

// wranglerArgs records the arguments the upload passes to wrangler.
type wranglerArgs struct{ command, file string }

// fakeWrangler returns a wrangler command that writes its arguments, one per
// line, to a file instead of uploading.
func fakeWrangler(t *testing.T) wranglerArgs {
	t.Helper()
	file := filepath.Join(t.TempDir(), "args")
	return wranglerArgs{command: "printf '%s\\n' >" + shellQuote(file), file: file}
}

// read maps each flag to the argument after it; "put" maps to the object.
func (w wranglerArgs) read(t *testing.T) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(w.file)
	must(t, err)
	args := strings.Split(strings.TrimSpace(string(raw)), "\n")
	values := map[string]string{}
	for i := 0; i+1 < len(args); i++ {
		values[args[i]] = args[i+1]
	}
	return values
}

// mustWrite writes content to name, creating its directory.
func mustWrite(t *testing.T, name, content string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(name), 0o755))
	must(t, os.WriteFile(name, []byte(content), 0o644))
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
