package skills

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

type Skill struct {
	Name        string
	Description string
	Path        string
	Dir         string
	Content     string
	Raw         string
	Always      bool
}

type Store struct {
	Root   string
	Skills []Skill
	ByName map[string]Skill
}

func LoadDir(root string) (*Store, error) {
	store := &Store{Root: root, ByName: map[string]Skill{}}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() || !strings.EqualFold(d.Name(), "SKILL.md") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		skill := parse(path, string(data))
		if _, exists := store.ByName[skill.Name]; exists {
			return nil
		}
		store.Skills = append(store.Skills, skill)
		store.ByName[skill.Name] = skill
		return nil
	})
	if err != nil {
		return store, err
	}
	sort.Slice(store.Skills, func(i, j int) bool {
		return strings.ToLower(store.Skills[i].Name) < strings.ToLower(store.Skills[j].Name)
	})
	return store, nil
}

func (s *Store) Get(name string) (Skill, bool) {
	if s == nil {
		return Skill{}, false
	}
	skill, ok := s.ByName[name]
	return skill, ok
}

func (s *Store) Catalog(descriptionChars int) string {
	if s == nil || len(s.Skills) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("<available_skills>\n")
	for _, skill := range s.Skills {
		description := SanitizeText(skill.Description)
		if description == "" {
			description = "No description"
		}
		description = TruncateRunes(description, descriptionChars)
		b.WriteString("  <skill>\n")
		b.WriteString("    <name>")
		b.WriteString(xmlEscape(skill.Name))
		b.WriteString("</name>\n")
		b.WriteString("    <description>")
		b.WriteString(xmlEscape(description))
		b.WriteString("</description>\n")
		if skill.Always {
			b.WriteString("    <always>true</always>\n")
		}
		b.WriteString("  </skill>\n")
	}
	b.WriteString("</available_skills>")
	return b.String()
}

func (s *Store) Always(maxChars int) string {
	if s == nil {
		return ""
	}
	var parts []string
	for _, skill := range s.Skills {
		if !skill.Always {
			continue
		}
		content := strings.TrimSpace(skill.Content)
		content = TruncateRunes(content, maxChars)
		parts = append(parts, "<skill name=\""+xmlEscape(skill.Name)+"\" always=\"true\">\n"+content+"\n</skill>")
	}
	return strings.Join(parts, "\n\n")
}

func (s *Store) ListFiles(skill Skill, max int) []string {
	var files []string
	if max <= 0 {
		return files
	}
	_ = filepath.WalkDir(skill.Dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if strings.EqualFold(d.Name(), "SKILL.md") {
			return nil
		}
		rel, err := filepath.Rel(skill.Dir, path)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, "../") || rel == ".." {
			return nil
		}
		files = append(files, rel)
		if len(files) >= max {
			return filepath.SkipAll
		}
		return nil
	})
	sort.Strings(files)
	return files
}

func parse(path, raw string) Skill {
	trimmed := strings.TrimPrefix(raw, "\ufeff")
	name := filepath.Base(filepath.Dir(path))
	description := ""
	always := false
	body := trimmed

	meta, rest, ok := frontmatter(trimmed)
	if ok {
		body = rest
		for _, line := range strings.Split(meta, "\n") {
			k, v, found := strings.Cut(line, ":")
			if !found {
				continue
			}
			key := strings.ToLower(strings.TrimSpace(k))
			val := strings.Trim(strings.TrimSpace(v), `"'`)
			switch key {
			case "name":
				if val != "" {
					name = val
				}
			case "description":
				description = val
			case "always":
				always = strings.EqualFold(val, "true") || val == "1"
			}
		}
	}
	if description == "" {
		for _, line := range strings.Split(body, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "---") {
				continue
			}
			description = line
			break
		}
	}
	return Skill{
		Name:        name,
		Description: description,
		Path:        path,
		Dir:         filepath.Dir(path),
		Content:     strings.TrimSpace(body),
		Raw:         raw,
		Always:      always,
	}
}

func frontmatter(text string) (meta, body string, ok bool) {
	if !strings.HasPrefix(text, "---") {
		return "", text, false
	}
	firstEnd := strings.IndexAny(text, "\r\n")
	if firstEnd < 0 {
		return "", text, false
	}
	if strings.TrimSpace(text[:firstEnd]) != "---" {
		return "", text, false
	}
	rest := text[firstEnd:]
	rest = strings.TrimLeft(rest, "\r\n")
	lines := strings.Split(rest, "\n")
	var metaLines []string
	for i, line := range lines {
		clean := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if clean == "---" {
			bodyStart := i + 1
			if bodyStart > len(lines) {
				bodyStart = len(lines)
			}
			return strings.Join(metaLines, "\n"), strings.Join(lines[bodyStart:], "\n"), true
		}
		metaLines = append(metaLines, clean)
	}
	return "", text, false
}

func SanitizeText(value string) string {
	value = strings.ReplaceAll(value, "`", "")
	value = strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, value)
	return strings.Join(strings.Fields(value), " ")
}

func TruncateRunes(value string, max int) string {
	if max <= 0 {
		return value
	}
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max]) + "... [truncated]"
}

func xmlEscape(value string) string {
	replacer := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&apos;",
	)
	return replacer.Replace(value)
}
