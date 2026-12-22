package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// The staged copy of every post points ogImage at the site cover.
const coverLine = `ogImage: "images/home/cover-c28e16237e46.png"` + "\n"

func TestPrepareWorkspaceStagesSiteCoverForSequoiaOnly(t *testing.T) {
	tempDir := t.TempDir()
	t.Chdir(tempDir)
	coverPath := filepath.Join(tempDir, "cover.png")
	mustWriteFile(t, coverPath, "png")
	postPath := filepath.Join(defaultContentDir, "go", "example.md")
	rawPost := "---\n" +
		`title: "Request coalescing with Go singleflight"` + "\n" +
		"aliases: []\n" +
		"---\n" +
		"Body.\n"
	mustWriteFile(t, postPath, rawPost)
	mustWriteFile(t, "sequoia.json", `{"contentDir":"old","imagesDir":"static"}`)
	mustWriteFile(t, ".sequoia-state.json", `{"posts":{}}`)

	stageDir := filepath.Join(tempDir, "stage")
	if err := prepareWorkspace(stageDir, coverPath); err != nil {
		t.Fatalf("prepareWorkspace() = %v, want nil", err)
	}

	wantPost := "---\n" +
		`title: "Request coalescing with Go singleflight"` + "\n" +
		coverLine +
		"aliases: []\n" +
		"---\n" +
		"Body.\n"
	if got := mustReadFile(t, filepath.Join(stageDir, postPath)); got != wantPost {
		t.Errorf("staged post is\n%s\nwant\n%s", got, wantPost)
	}
	stagedCover := filepath.Join(stageDir, filepath.FromSlash(defaultSiteCoverRel))
	if got := mustReadFile(t, stagedCover); got != "png" {
		t.Errorf("staged cover is %q, want %q", got, "png")
	}

	var config map[string]any
	stagedConfig := mustReadFile(t, filepath.Join(stageDir, "sequoia.json"))
	if err := json.Unmarshal([]byte(stagedConfig), &config); err != nil {
		t.Fatalf("parse staged sequoia.json: %v", err)
	}
	if got := config["contentDir"]; got != defaultContentDir {
		t.Errorf("staged contentDir is %v, want %q", got, defaultContentDir)
	}
	if got := config["imagesDir"]; got != defaultImagesDir {
		t.Errorf("staged imagesDir is %v, want %q", got, defaultImagesDir)
	}

	if got := mustReadFile(t, postPath); got != rawPost {
		t.Errorf("the source post changed to\n%s\nwant it untouched", got)
	}
}

func TestPrepareWorkspaceDoesNotInjectCoverIntoSectionIndexes(t *testing.T) {
	tempDir := t.TempDir()
	t.Chdir(tempDir)
	coverPath := filepath.Join(tempDir, "cover.png")
	mustWriteFile(t, coverPath, "png")
	indexPath := filepath.Join(defaultContentDir, "javascript", "_index.md")
	rawIndex := "---\n" +
		`title: "JavaScript"` + "\n" +
		`description: "The JavaScript programming language."` + "\n" +
		"---\n"
	mustWriteFile(t, indexPath, rawIndex)
	mustWriteFile(t, "sequoia.json", `{"contentDir":"old","imagesDir":"static"}`)

	stageDir := filepath.Join(tempDir, "stage")
	if err := prepareWorkspace(stageDir, coverPath); err != nil {
		t.Fatalf("prepareWorkspace() = %v, want nil", err)
	}

	if got := mustReadFile(t, filepath.Join(stageDir, indexPath)); got != rawIndex {
		t.Errorf("staged section index is\n%s\nwant it unchanged", got)
	}
}

func TestPrepareWorkspaceStripsEmptyAtURI(t *testing.T) {
	tempDir := t.TempDir()
	t.Chdir(tempDir)
	coverPath := filepath.Join(tempDir, "cover.png")
	mustWriteFile(t, coverPath, "png")
	mustWriteFile(t, "sequoia.json", `{"contentDir":"old","imagesDir":"static"}`)
	posts := []struct {
		name, file, raw, want string
	}{
		{
			name: "an unpublished post drops its empty atUri",
			file: "new.md",
			raw: "---\n" +
				`title: "New post"` + "\n" +
				"aliases: []\n" +
				"atprotoPath: /go/new-post/\n" +
				`atUri: ""` + "\n" +
				"---\n" +
				"Body.\n",
			want: "---\n" +
				`title: "New post"` + "\n" +
				coverLine +
				"aliases: []\n" +
				"atprotoPath: /go/new-post/\n" +
				"---\n" +
				"Body.\n",
		},
		{
			name: "a published post keeps its atUri",
			file: "published.md",
			raw: "---\n" +
				`title: "Published post"` + "\n" +
				"aliases: []\n" +
				"atprotoPath: /go/published-post/\n" +
				`atUri: "at://did:plc:example/site.standard.document/abc"` + "\n" +
				"---\n" +
				"Body.\n",
			want: "---\n" +
				`title: "Published post"` + "\n" +
				coverLine +
				"aliases: []\n" +
				"atprotoPath: /go/published-post/\n" +
				`atUri: "at://did:plc:example/site.standard.document/abc"` + "\n" +
				"---\n" +
				"Body.\n",
		},
	}
	for _, post := range posts {
		mustWriteFile(t, filepath.Join(defaultContentDir, "go", post.file), post.raw)
	}

	stageDir := filepath.Join(tempDir, "stage")
	if err := prepareWorkspace(stageDir, coverPath); err != nil {
		t.Fatalf("prepareWorkspace() = %v, want nil", err)
	}

	for _, post := range posts {
		t.Run(post.name, func(t *testing.T) {
			staged := filepath.Join(stageDir, defaultContentDir, "go", post.file)
			if got := mustReadFile(t, staged); got != post.want {
				t.Errorf("staged %s is\n%s\nwant\n%s", post.file, got, post.want)
			}
		})
	}
}

func TestOrphanDocumentsOnlyDeletesUnreferencedDuplicates(t *testing.T) {
	records := []document{
		{URI: "at://did/site.standard.document/live", Path: "/go/gofix/"},
		{URI: "at://did/site.standard.document/dupe1", Path: "/go/gofix/"},
		{URI: "at://did/site.standard.document/dupe2", Path: "/go/gofix/"},
		{URI: "at://did/site.standard.document/other", Path: "/go/other/"},
		{URI: "at://did/site.standard.document/stray", Path: "/go/deleted-post/"},
		{URI: "at://did/site.standard.document/blank", Path: ""},
	}
	referenced := map[string]bool{
		"at://did/site.standard.document/live":  true,
		"at://did/site.standard.document/other": true,
	}

	var got []string
	for _, orphan := range orphanDocuments(records, referenced) {
		got = append(got, orphan.URI)
	}

	want := []string{
		"at://did/site.standard.document/dupe1",
		"at://did/site.standard.document/dupe2",
	}
	if !slices.Equal(got, want) {
		t.Errorf("orphanDocuments() URIs are %q, want %q", got, want)
	}
}

func TestSyncBackAfterPublishPreservesPartialPublishState(t *testing.T) {
	tempDir := t.TempDir()
	t.Chdir(tempDir)
	stageDir := filepath.Join(tempDir, "stage")
	if err := os.MkdirAll(filepath.Join(stageDir, defaultContentDir), 0o755); err != nil {
		t.Fatal(err)
	}
	stagedState := `{"posts":{"content/go/example.md":` +
		`{"contentHash":"abc","atUri":"at://example","slug":"example"}}}`
	mustWriteFile(t, filepath.Join(stageDir, ".sequoia-state.json"), stagedState)

	publishErr := errors.New("publish failed after partial progress")
	err := syncBackAfterPublish(stageDir, func() error { return publishErr })
	if !errors.Is(err, publishErr) {
		t.Errorf("syncBackAfterPublish() = %v, want the publish error", err)
	}

	if got := mustReadFile(t, ".sequoia-state.json"); got != stagedState {
		t.Errorf("after a failed publish, the root state is\n%s\nwant the staged state\n%s",
			got, stagedState)
	}
}

// mustWriteFile writes content to name, creating its directory.
func mustWriteFile(t *testing.T, name, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustReadFile(t *testing.T, name string) string {
	t.Helper()
	content, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}
