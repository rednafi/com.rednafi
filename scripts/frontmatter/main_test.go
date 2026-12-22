package main

import (
	"strings"
	"testing"
)

func TestNormalizePostFrontmatterPinsSlugAndAtprotoPathToFilePath(t *testing.T) {
	raw := `---
title: "Old"
slug: wrong
date: 2026-06-30
description: >-
    A short description.
tags:
    - Go
aliases: []
discussions: []
mermaid: false
type_label: ""
atprotoPath: /wrong/path/
atUri: ""
---
Body.
`

	file := "content/go/request_coalescing.md"
	got, err := normalizePostFrontmatter(raw, file, "shards")
	if err != nil {
		t.Fatalf("normalizePostFrontmatter(%s) error = %v, want nil", file, err)
	}
	for _, want := range []string{
		"slug: request-coalescing\n",
		"atprotoPath: /go/request-coalescing/\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("normalizePostFrontmatter(%s) lacks %q:\n%s", file, want, got)
		}
	}
}

func TestNormalizePostFrontmatterRejectsUnknownKeys(t *testing.T) {
	raw := `---
title: "Old"
slug: old
date: 2026-06-30
description: >-
    A short description.
tags:
    - Go
images: []
aliases: []
discussions: []
mermaid: false
type_label: ""
atprotoPath: /go/old/
atUri: ""
---
Body.
`

	_, err := normalizePostFrontmatter(raw, "content/go/old.md", "shards")
	want := `unknown frontmatter key "images"`
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("normalizePostFrontmatter(content/go/old.md) error = %v, want %s",
			err, want)
	}
}
