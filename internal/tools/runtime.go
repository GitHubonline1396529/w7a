package tools

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"w7a/internal/config"
	"w7a/internal/platform"
	"w7a/internal/skills"
)

type fileStamp struct {
	Size    int64
	ModTime time.Time
}

type Runtime struct {
	Tools             config.ToolsConfig
	Command           config.CommandConfig
	Workspace         string
	BaseDir           string
	SkillsDir         string
	ArtifactsDir      string
	Prompter          Prompter
	Skills            *skills.Store
	Backups           *BackupStore
	TrustedSkills     bool
	SkillsEnabled     bool
	MaxSkillChars     int
	MaxSkillFiles     int
	PowerShellVersion string
	PowerShellMajor   int
	IsSkillLoaded     func(string) bool

	mu           sync.Mutex
	always       map[string]bool
	lastRead     map[string]fileStamp
	readEncoding map[string]string
	lastBackup   *Backup
}

func NewRuntime(cfg config.Config, baseDir string, prompter Prompter, store *skills.Store) (*Runtime, error) {
	cwd, err := os.Getwd()
	if err != nil {
		cwd = baseDir
	}
	workspace := strings.TrimSpace(cfg.Tools.Workspace)
	if workspace == "" || workspace == "." {
		workspace = cwd
	} else if !filepath.IsAbs(workspace) {
		workspace = filepath.Join(cwd, workspace)
	}
	workspace, err = filepath.Abs(filepath.Clean(workspace))
	if err != nil {
		return nil, err
	}
	if info, statErr := os.Stat(workspace); statErr != nil || !info.IsDir() {
		return nil, fmt.Errorf("workspace is not a directory: %s", workspace)
	}

	skillsDir := strings.TrimSpace(cfg.Skills.Dir)
	if skillsDir == "" {
		skillsDir = "skills"
	}
	if !filepath.IsAbs(skillsDir) {
		skillsDir = filepath.Join(baseDir, skillsDir)
	}
	skillsDir, _ = filepath.Abs(filepath.Clean(skillsDir))

	backupDir := cfg.Tools.BackupDir
	if backupDir == "" {
		backupDir = filepath.Join(".agent", "backups")
	}
	if !filepath.IsAbs(backupDir) {
		backupDir = filepath.Join(workspace, backupDir)
	}

	artifactDir := cfg.Tools.ArtifactDir
	if artifactDir == "" {
		artifactDir = filepath.Join(".w7a", "artifacts")
	}
	if !filepath.IsAbs(artifactDir) {
		artifactDir = filepath.Join(workspace, artifactDir)
	}

	return &Runtime{
		Tools:         cfg.Tools,
		Command:       cfg.Command,
		Workspace:     workspace,
		BaseDir:       baseDir,
		SkillsDir:     skillsDir,
		ArtifactsDir:  artifactDir,
		Prompter:      prompter,
		Skills:        store,
		Backups:       NewBackupStore(backupDir, cfg.Tools.BackupLimit, cfg.Tools.BackupMaxBytes),
		TrustedSkills: cfg.Skills.TrustedRead,
		SkillsEnabled: cfg.Skills.Enabled,
		MaxSkillChars: cfg.Skills.MaxChars,
		MaxSkillFiles: cfg.Skills.MaxFiles,
		always:        map[string]bool{},
		lastRead:      map[string]fileStamp{},
		readEncoding:  map[string]string{},
	}, nil
}

func (r *Runtime) DetectPowerShell() {
	if !strings.EqualFold(r.Command.Shell, "powershell") {
		return
	}
	configured := strings.ToLower(strings.TrimSpace(r.Command.PowerShellVersion))
	switch configured {
	case "2", "2.0", "win7":
		r.PowerShellVersion = "2.0"
		r.PowerShellMajor = 2
		return
	case "", "auto", "detect":
		if value, major, ok := powerShellRegistryVersion(); ok && value != "" {
			r.PowerShellVersion = value
			r.PowerShellMajor = major
			return
		}
		path, err := findPowerShell(r.Command.PowerShellPath)
		if err != nil {
			return
		}
		fileMajor, fileMinor, build, ok := powerShellFileVersion(path)
		if !ok {
			return
		}
		name, productMajor := powerShellVersionName(fileMajor, fileMinor, build)
		if name == "" {
			return
		}
		r.PowerShellVersion = name
		r.PowerShellMajor = productMajor
	default:
		r.PowerShellVersion = configured
		r.PowerShellMajor = parseMajor(configured)
	}
}

func parseMajor(version string) int {
	for i, r := range version {
		if r < '0' || r > '9' {
			if i == 0 {
				return 0
			}
			version = version[:i]
			break
		}
	}
	major, _ := strconv.Atoi(version)
	return major
}

func (r *Runtime) Resolve(path string) (abs string, outside bool, trusted bool, err error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", false, false, errors.New("path is required")
	}
	if strings.ContainsRune(path, 0) {
		return "", false, false, errors.New("path contains a null byte")
	}
	if strings.HasPrefix(path, "~") && (len(path) == 1 || path[1] == '\\' || path[1] == '/') {
		home, homeErr := os.UserHomeDir()
		if homeErr == nil {
			path = filepath.Join(home, strings.TrimLeft(path[1:], `\/`))
		}
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(r.Workspace, path)
	}
	path, err = filepath.Abs(filepath.Clean(path))
	if err != nil {
		return "", false, false, err
	}
	path = realPath(path)
	if err := r.checkProtected(path); err != nil {
		return "", false, false, err
	}
	outside = !isWithin(r.Workspace, path)
	trusted = r.TrustedSkills && isWithin(r.SkillsDir, path)
	return path, outside, trusted, nil
}

func (r *Runtime) checkProtected(path string) error {
	for _, protected := range r.Tools.ProtectedPaths {
		protected = strings.TrimSpace(protected)
		if protected == "" {
			continue
		}
		if !filepath.IsAbs(protected) {
			protected = filepath.Join(r.Workspace, protected)
		}
		if isWithin(protected, path) {
			return fmt.Errorf("path is protected: %s", path)
		}
	}
	return nil
}

func (r *Runtime) ValidateWritePath(path string) error {
	base := strings.ToUpper(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
	switch base {
	case "CON", "PRN", "AUX", "NUL":
		return fmt.Errorf("reserved Windows device name: %s", base)
	}
	if strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT") {
		if len(base) == 4 && base[3] >= '1' && base[3] <= '9' {
			return fmt.Errorf("reserved Windows device name: %s", base)
		}
	}
	return nil
}

func (r *Runtime) AuthorizeRead(_ context.Context, tool, path string, outside, trusted bool) error {
	if !outside || trusted {
		return nil
	}
	if !r.Tools.ConfirmOutsideWorkspace {
		return nil
	}
	return r.confirm(ConfirmRequest{
		Action:      "read outside workspace",
		Tool:        tool,
		Path:        path,
		CWD:         r.Workspace,
		Reason:      "path is outside the workspace",
		AlwaysKey:   "read:" + tool + ":" + strings.ToLower(filepath.Dir(path)),
		AlwaysLabel: "read in " + filepath.Dir(path),
	})
}

func (r *Runtime) AuthorizeWrite(ctx context.Context, tool, path string, outside bool, backup bool, detail string) error {
	if !outside && !r.Tools.ConfirmWrites {
		return nil
	}
	return r.confirm(ConfirmRequest{
		Action:      "write file",
		Tool:        tool,
		Path:        path,
		CWD:         r.Workspace,
		Reason:      writeReason(outside),
		Detail:      detail,
		Backup:      backup,
		AlwaysKey:   "write:" + tool + ":" + strings.ToLower(filepath.Dir(path)),
		AlwaysLabel: "write in " + filepath.Dir(path),
	})
}

func writeReason(outside bool) string {
	if outside {
		return "path is outside the workspace"
	}
	return "confirm_writes is enabled"
}

func (r *Runtime) confirm(req ConfirmRequest) error {
	if r.Prompter == nil {
		return errors.New("permission denied: no interactive prompter")
	}
	if req.AlwaysKey != "" {
		r.mu.Lock()
		allowed := r.always[req.AlwaysKey]
		r.mu.Unlock()
		if allowed {
			return nil
		}
	}
	decision, err := r.Prompter.Confirm(context.Background(), req)
	if err != nil {
		return err
	}
	switch decision {
	case AllowOnce:
		return nil
	case AllowAlways:
		if req.AlwaysKey != "" {
			r.mu.Lock()
			r.always[req.AlwaysKey] = true
			r.mu.Unlock()
		}
		return nil
	default:
		return errors.New("permission denied by user")
	}
}

func (r *Runtime) RecordRead(path, encoding string, info os.FileInfo) {
	if info == nil {
		var err error
		info, err = os.Stat(path)
		if err != nil {
			return
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lastRead[strings.ToLower(path)] = fileStamp{Size: info.Size(), ModTime: info.ModTime()}
	if encoding != "" {
		r.readEncoding[strings.ToLower(path)] = encoding
	}
}

func (r *Runtime) ReadStamp(path string) (fileStamp, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	stamp, ok := r.lastRead[strings.ToLower(path)]
	return stamp, ok
}

func (r *Runtime) EncodingFor(path string) (string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	enc, ok := r.readEncoding[strings.ToLower(path)]
	return enc, ok
}

func (r *Runtime) DefaultReadEncoding() string {
	return platform.NormalizeEncoding(r.Tools.DefaultEncoding)
}

func (r *Runtime) NewFileEncoding() string {
	return platform.NormalizeEncoding(r.Tools.NewFileEncoding)
}

// SaveArtifact writes the full text of a tool result to the artifacts
// directory and returns its absolute path. Artifacts are inside the workspace
// so read_file can load them without an outside-workspace confirmation.
func (r *Runtime) SaveArtifact(tool, content string) (string, error) {
	if r == nil || content == "" {
		return "", nil
	}
	if err := os.MkdirAll(r.ArtifactsDir, 0755); err != nil {
		return "", err
	}
	base := sanitizeName(tool)
	if base == "" {
		base = "tool"
	}
	stamp := time.Now().Format("20060102-150405.000000")
	name := stamp + "-" + base + ".log"
	path := filepath.Join(r.ArtifactsDir, name)
	for i := 1; ; i++ {
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			break
		}
		path = filepath.Join(r.ArtifactsDir, fmt.Sprintf("%s-%d-%s.log", stamp, i, base))
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		return "", err
	}
	return path, nil
}

func (r *Runtime) SaveBackup(path string) (Backup, error) {
	backup, err := r.Backups.Save(path)
	if err != nil {
		return Backup{}, err
	}
	if backup.Path != "" {
		r.mu.Lock()
		r.lastBackup = &backup
		r.mu.Unlock()
	}
	return backup, nil
}

func (r *Runtime) UndoLast() (string, error) {
	r.mu.Lock()
	backup := r.lastBackup
	r.mu.Unlock()
	if backup == nil {
		return "", errors.New("no file backup available in this session")
	}
	if err := copyFile(backup.Path, backup.Original); err != nil {
		return "", err
	}
	_ = os.Remove(backup.Path)
	r.mu.Lock()
	r.lastBackup = nil
	r.mu.Unlock()
	return backup.Original, nil
}

func realPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	parent := filepath.Dir(path)
	if resolved, err := filepath.EvalSymlinks(parent); err == nil {
		return filepath.Join(resolved, filepath.Base(path))
	}
	return filepath.Clean(path)
}

func isWithin(root, path string) bool {
	root = normalizePath(root)
	path = normalizePath(path)
	if root == "" || path == "" {
		return false
	}
	if root == path {
		return true
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

func normalizePath(path string) string {
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" {
		path = strings.ToLower(path)
	}
	return path
}
