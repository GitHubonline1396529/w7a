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
	Targets     []string
}

// Mode is the resolved loading mode of a skill after configuration overrides
// and target filtering.
type Mode string

const (
	// ModeAlways inlines the full skill body into the system prompt.
	ModeAlways Mode = "always"
	// ModeCatalog lists only the name and description; read_skill loads the body.
	ModeCatalog Mode = "catalog"
	// ModeOff hides the skill from the catalog and from read_skill.
	ModeOff Mode = "off"
)

// ParseMode canonicalizes a configured mode. The second result is false when
// the value is not recognised.
func ParseMode(value string) (Mode, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "always", "inline", "on-always":
		return ModeAlways, true
	case "catalog", "on", "lazy", "on-demand":
		return ModeCatalog, true
	case "off", "none", "disabled", "false":
		return ModeOff, true
	default:
		return "", false
	}
}

// Options configures loading. Overrides maps a skill name to "always",
// "catalog", or "off". Target is the compatibility target ("win7", "win10",
// ...); a skill with no targets applies everywhere, and an empty Target keeps
// every target-scoped skill enabled.
type Options struct {
	Overrides map[string]string
	Target    string
}

type Store struct {
	Root      string
	Skills    []Skill
	ByName    map[string]Skill
	Overrides map[string]string
	Target    string
}

func LoadDir(root string, opts Options) (*Store, error) {
	store := &Store{
		Root:      root,
		ByName:    map[string]Skill{},
		Overrides: opts.Overrides,
		Target:    strings.ToLower(strings.TrimSpace(opts.Target)),
	}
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

// ModeOfNamed resolves a skill mode by name. Unknown or disabled skills report
// ModeOff so callers never advertise a skill that cannot be loaded.
func (s *Store) ModeOfNamed(name string) Mode {
	skill, ok := s.Get(name)
	if !ok {
		return ModeOff
	}
	return s.ModeOf(skill)
}

// Lookup returns a skill and its resolved mode. The boolean reports whether the
// skill exists at all; a disabled skill exists but has ModeOff.
func (s *Store) Lookup(name string) (Skill, Mode, bool) {
	skill, ok := s.Get(name)
	if !ok {
		return Skill{}, ModeOff, false
	}
	return skill, s.ModeOf(skill), true
}

// ModeOf resolves the effective mode: config overrides win over the SKILL.md
// default, and an always skill whose targets do not match the compatibility
// target falls back to the catalog.
func (s *Store) ModeOf(skill Skill) Mode {
	if s != nil {
		if mode, ok := ParseMode(s.Overrides[skill.Name]); ok {
			return mode
		}
	}
	if !skill.Always {
		return ModeCatalog
	}
	if s == nil || !s.targetMatches(skill) {
		return ModeCatalog
	}
	return ModeAlways
}

func (s *Store) targetMatches(skill Skill) bool {
	if len(skill.Targets) == 0 || s.Target == "" {
		return true
	}
	for _, target := range skill.Targets {
		if strings.EqualFold(strings.TrimSpace(target), s.Target) {
			return true
		}
	}
	return false
}

func (s *Store) Catalog(descriptionChars int) string {
	if s == nil || len(s.Skills) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("<available_skills>\n")
	count := 0
	for _, skill := range s.Skills {
		mode := s.ModeOf(skill)
		if mode == ModeOff {
			continue
		}
		count++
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
		if mode == ModeAlways {
			b.WriteString("    <always>true</always>\n")
		}
		b.WriteString("  </skill>\n")
	}
	b.WriteString("</available_skills>")
	if count == 0 {
		return ""
	}
	return b.String()
}

func (s *Store) Always(maxChars int) string {
	if s == nil {
		return ""
	}
	var parts []string
	for _, skill := range s.Skills {
		if s.ModeOf(skill) != ModeAlways {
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
	var targets []string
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
			case "targets":
				targets = splitList(val)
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
		Targets:     targets,
	}
}

// splitList parses a comma- or space-separated frontmatter list such as
// "win7,win8" or "[win7, win8]".
func splitList(value string) []string {
	value = strings.TrimSpace(value)
	value = strings.TrimPrefix(value, "[")
	value = strings.TrimSuffix(value, "]")
	fields := strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t'
	})
	var out []string
	for _, field := range fields {
		field = strings.Trim(strings.TrimSpace(field), `"'`)
		if field != "" {
			out = append(out, field)
		}
	}
	return out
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
