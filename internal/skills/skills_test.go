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

	store, err := LoadDir(dir, Options{})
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
	store, err := LoadDir(dir, Options{})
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
	store, err := LoadDir(dir, Options{})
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
	store, err := LoadDir(dir, Options{})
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

func TestTargetScopedAlwaysFallsBackToCatalog(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "win7", `---
name: win7
description: win7 rules
always: true
targets: win7, win8
---

WIN7 BODY
`)

	modern, err := LoadDir(dir, Options{Target: "win10"})
	if err != nil {
		t.Fatal(err)
	}
	if got := modern.Always(2500); got != "" {
		t.Fatalf("always = %q, want empty for a non-matching target", got)
	}
	catalog := modern.Catalog(300)
	if !strings.Contains(catalog, "<name>win7</name>") {
		t.Fatalf("catalog should still list the skill: %q", catalog)
	}
	if strings.Contains(catalog, "<always>true</always>") {
		t.Fatalf("catalog must not mark a demoted skill as always: %q", catalog)
	}
	if mode := modern.ModeOfNamed("win7"); mode != ModeCatalog {
		t.Fatalf("mode = %q, want catalog", mode)
	}
	if _, mode, ok := modern.Lookup("win7"); !ok || mode != ModeCatalog {
		t.Fatalf("lookup = %q, %t; want catalog, true", mode, ok)
	}

	legacy, err := LoadDir(dir, Options{Target: "win7"})
	if err != nil {
		t.Fatal(err)
	}
	if got := legacy.Always(2500); !strings.Contains(got, "WIN7 BODY") {
		t.Fatalf("always = %q, want the body for a matching target", got)
	}
	if !strings.Contains(legacy.Catalog(300), "<always>true</always>") {
		t.Fatalf("matching target should mark the skill as always: %q", legacy.Catalog(300))
	}
}

func TestOverridesTakePrecedenceOverFrontmatter(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "always", "---\nname: always\ndescription: always\nalways: true\n---\nALWAYS BODY\n")
	writeSkill(t, dir, "lazy", "---\nname: lazy\ndescription: lazy\n---\nLAZY BODY\n")

	store, err := LoadDir(dir, Options{
		Target: "win7",
		Overrides: map[string]string{
			"always": "catalog",
			"lazy":   "always",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	always := store.Always(2500)
	if strings.Contains(always, "ALWAYS BODY") {
		t.Fatalf("override should demote the always skill: %q", always)
	}
	if !strings.Contains(always, "LAZY BODY") {
		t.Fatalf("override should inline the lazy skill: %q", always)
	}

	off, err := LoadDir(dir, Options{Overrides: map[string]string{"lazy": "off"}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(off.Catalog(300), "<name>lazy</name>") {
		t.Fatalf("off skill must not appear in the catalog: %q", off.Catalog(300))
	}
	if _, mode, ok := off.Lookup("lazy"); !ok || mode != ModeOff {
		t.Fatalf("lookup = %q, %t; want off, true", mode, ok)
	}
}

func TestTargetsAcceptBracketSyntax(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "both", "---\nname: both\ndescription: both\nalways: true\ntargets: [win7, win10]\n---\nB\n")
	store, err := LoadDir(dir, Options{Target: "win10"})
	if err != nil {
		t.Fatal(err)
	}
	if mode := store.ModeOfNamed("both"); mode != ModeAlways {
		t.Fatalf("mode = %q, want always", mode)
	}
}
