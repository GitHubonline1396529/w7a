package skills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSkill(t *testing.T, root, dir, body string) {
	t.Helper()
	path := filepath.Join(root, dir)
	if err := os.MkdirAll(path, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "SKILL.md"), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadParsesFrontmatterAndAlways(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "win7", `---
name: win7
description: Windows 7 rules
always: true
---

# Win7
Use PowerShell 2.0.
`)
	writeSkill(t, dir, "file-tools", `---
name: file-tools
description: File tool guidance
---

# File tools
`)

	store, err := LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(store.Skills) != 2 {
		t.Fatalf("skills = %#v", store.Skills)
	}
	win7, ok := store.Get("win7")
	if !ok {
		t.Fatal("win7 not found")
	}
	if !win7.Always || win7.Description != "Windows 7 rules" {
		t.Fatalf("win7 = %#v", win7)
	}
	if strings.Contains(win7.Content, "name: win7") {
		t.Fatalf("frontmatter leaked into content: %q", win7.Content)
	}
}

func TestCatalogContainsNamesAndDescriptionsOnly(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "one", "---\nname: one\ndescription: first skill\n---\nSECRET BODY\n")
	store, err := LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	catalog := store.Catalog(300)
	if !strings.Contains(catalog, "<name>one</name>") || !strings.Contains(catalog, "first skill") {
		t.Fatalf("catalog = %q", catalog)
	}
	if strings.Contains(catalog, "SECRET BODY") {
		t.Fatalf("catalog must not contain body: %q", catalog)
	}
}

func TestAlwaysContainsOnlyAlwaysSkills(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "always", "---\nname: always\ndescription: always\nalways: true\n---\nALWAYS BODY\n")
	writeSkill(t, dir, "lazy", "---\nname: lazy\ndescription: lazy\n---\nLAZY BODY\n")
	store, err := LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	always := store.Always(2500)
	if !strings.Contains(always, "ALWAYS BODY") || strings.Contains(always, "LAZY BODY") {
		t.Fatalf("always = %q", always)
	}
}

func TestListFilesSkipsManifest(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "one", "---\nname: one\ndescription: one\n---\nbody\n")
	ref := filepath.Join(dir, "one", "references")
	if err := os.MkdirAll(ref, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ref, "guide.md"), []byte("guide"), 0644); err != nil {
		t.Fatal(err)
	}
	store, err := LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	skill, _ := store.Get("one")
	files := store.ListFiles(skill, 20)
	if len(files) != 1 || files[0] != "references/guide.md" {
		t.Fatalf("files = %#v", files)
	}
}

func TestSanitizeAndTruncate(t *testing.T) {
	if got := SanitizeText("a`b\nc\t d"); got != "ab c d" {
		t.Fatalf("SanitizeText = %q", got)
	}
	if got := TruncateRunes("abcdef", 3); !strings.HasPrefix(got, "abc") {
		t.Fatalf("TruncateRunes = %q", got)
	}
}
