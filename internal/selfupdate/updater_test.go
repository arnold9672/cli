// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package selfupdate

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"code.byted.org/lark_search/larksuite-cli/internal/vfs"
)

// executableTestFS mocks vfs for tests that still need vfs.Executable.
type executableTestFS struct {
	vfs.OsFs
	exe      string
	resolved string
}

func (f executableTestFS) Executable() (string, error) { return f.exe, nil }
func (f executableTestFS) EvalSymlinks(path string) (string, error) {
	if f.resolved != "" {
		return f.resolved, nil
	}
	return f.OsFs.EvalSymlinks(path)
}

// lookPathMock patches execLookPath within VerifyBinary for controlled testing.
// Do not use t.Parallel() in tests that install this mock — it mutates a package-level var.
type lookPathMock struct {
	oldLookPath func(string) (string, error)
	result      string
	resultErr   error
}

func (m *lookPathMock) install(bin string) {
	m.oldLookPath = execLookPath
	execLookPath = func(name string) (string, error) {
		if name == bin {
			return m.result, m.resultErr
		}
		return m.oldLookPath(name)
	}
}

func (m *lookPathMock) restore() {
	execLookPath = m.oldLookPath
}

func TestResolveExe(t *testing.T) {
	u := New()
	p, err := u.resolveExe()
	if err != nil {
		t.Fatalf("resolveExe() error: %v", err)
	}
	if !filepath.IsAbs(p) {
		t.Errorf("expected absolute path, got: %s", p)
	}
}

func TestPrepareSelfReplace_ReturnsNoError(t *testing.T) {
	u := New()
	restore, err := u.PrepareSelfReplace()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	restore()
}

func TestCleanupStaleFiles_NoPanic(t *testing.T) {
	u := New()
	u.CleanupStaleFiles()
}

func TestDetectInstallMethodMemorySource(t *testing.T) {
	oldFS := vfs.DefaultFS
	t.Cleanup(func() { vfs.DefaultFS = oldFS })
	t.Setenv("LARK_CLI_WORK_MAP_DIR", "/home/me/src/lark-memory")

	exe := "/home/me/.local/libexec/lark-work-map-cli/lark-cli"
	vfs.DefaultFS = executableTestFS{exe: exe, resolved: exe}

	got := New().DetectInstallMethod()
	if got.Method != InstallWorkMapSource {
		t.Fatalf("Method = %v, want InstallWorkMapSource", got.Method)
	}
	if got.SourceDir != "/home/me/src/lark-memory" {
		t.Fatalf("SourceDir = %q", got.SourceDir)
	}
	if got.AppDir != "/home/me/.local/libexec/lark-work-map-cli" {
		t.Fatalf("AppDir = %q", got.AppDir)
	}
	if got.WrapperPath != "/home/me/.local/bin/lark-work-map-cli" {
		t.Fatalf("WrapperPath = %q", got.WrapperPath)
	}
}

func TestDetectLegacyWorkMapInstallKeepsOldPaths(t *testing.T) {
	oldFS := vfs.DefaultFS
	t.Cleanup(func() { vfs.DefaultFS = oldFS })
	t.Setenv("LARK_CLI_MEMORY_DIR", "/home/me/old-map-source")
	t.Setenv("LARK_CLI_WORK_MAP_DIR", "/home/me/new-map-source")
	exe := "/home/me/custom/libexec/lark-memory-cli/lark-cli"
	vfs.DefaultFS = executableTestFS{exe: exe, resolved: exe}
	got := New().DetectInstallMethod()
	if got.Method != InstallWorkMapSource || got.SourceDir != "/home/me/old-map-source" || got.WrapperPath != "/home/me/custom/bin/lark-memory-cli" {
		t.Fatalf("legacy work map detection = %+v", got)
	}
}

func TestLegacyWorkMapSkillsPreserveDisabledState(t *testing.T) {
	home, source := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	writeTestSkill(t, source, legacyWorkMapSkill, "legacy map selector")
	writeTestSkill(t, source, "lark-shared", "shared")
	if err := os.WriteFile(filepath.Join(source, "skills", "memory-managed-skills.txt"), []byte("memory-get\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	disabled := filepath.Join(home, ".agents", "skills", ".disabled", legacyWorkMapSkill)
	if err := os.MkdirAll(disabled, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestSkill(t, filepath.Join(home, ".agents"), "memory-list", "normal Memory list")
	_, _, warning := syncWorkMapSkillsPreservingState(source, "memory-managed-skills.txt", legacyWorkMapSkill)
	if warning != "" {
		t.Fatal(warning)
	}
	assertFileContent(t, filepath.Join(disabled, "SKILL.md"), "legacy map selector")
	assertFileContent(t, filepath.Join(home, ".agents", "skills", "memory-list", "SKILL.md"), "normal Memory list")
	for _, name := range []string{legacyWorkMapSkill, memoryPrimarySkill} {
		if _, err := os.Stat(filepath.Join(home, ".agents", "skills", name)); !os.IsNotExist(err) {
			t.Fatalf("unexpected active skill %s: %v", name, err)
		}
	}
}

func TestSyncMemoryWrapperPreservingStateKeepsDisabledWrapper(t *testing.T) {
	dir := t.TempDir()
	appDir := filepath.Join(dir, "app")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatalf("mkdir app dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(appDir, "lark-cli"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write app binary: %v", err)
	}

	wrapper := filepath.Join(dir, "bin", "lark-work-map-cli")
	disabled := disabledSiblingPath(wrapper)
	if err := os.MkdirAll(filepath.Dir(disabled), 0o755); err != nil {
		t.Fatalf("mkdir disabled wrapper dir: %v", err)
	}
	if err := os.WriteFile(disabled, []byte("old wrapper"), 0o755); err != nil {
		t.Fatalf("write disabled wrapper: %v", err)
	}

	got, err := syncMemoryWrapperPreservingState(appDir, wrapper)
	if err != nil {
		t.Fatalf("syncMemoryWrapperPreservingState() error: %v", err)
	}
	if got != disabled {
		t.Fatalf("wrapper path = %q, want disabled path %q", got, disabled)
	}
	if _, err := os.Stat(wrapper); !os.IsNotExist(err) {
		t.Fatalf("active wrapper exists after disabled sync: %v", err)
	}
	data, err := os.ReadFile(disabled)
	if err != nil {
		t.Fatalf("read disabled wrapper: %v", err)
	}
	if strings.Contains(string(data), "open.feishu-pre.cn") {
		t.Fatalf("disabled wrapper should not force pre base URL: %s", data)
	}
	if !strings.Contains(string(data), filepath.Join(appDir, "lark-cli")) {
		t.Fatalf("disabled wrapper does not point at app binary: %s", data)
	}
}

func TestSyncMemorySkillsPreservesDisabledState(t *testing.T) {
	for _, tc := range []struct {
		name, root, skill string
	}{
		{"current selector", ".agents", "work-map"},
		{"Codex work map selector", ".codex", "work-map"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			sourceDir := t.TempDir()
			writeTestSkill(t, sourceDir, "work-map", "work-map-v2")
			writeTestSkill(t, sourceDir, "lark-shared", "shared-v2")
			writeManagedMemorySkillsManifest(t, sourceDir, "work-map")
			oldSkill := filepath.Join(home, tc.root, "skills", ".disabled", tc.skill)
			if err := os.MkdirAll(oldSkill, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(oldSkill, "SKILL.md"), []byte("memory-v1"), 0o644); err != nil {
				t.Fatal(err)
			}

			synced, archived, warning := syncMemorySkillsPreservingState(sourceDir)
			if warning != "" || len(archived) != 0 {
				t.Fatalf("sync warning = %q, archived = %v", warning, archived)
			}
			root := filepath.Join(home, ".agents", "skills")
			disabled := filepath.Join(root, ".disabled", "work-map")
			assertFileContent(t, filepath.Join(disabled, "SKILL.md"), "work-map-v2")
			if _, err := os.Stat(filepath.Join(root, "work-map")); !os.IsNotExist(err) {
				t.Fatalf("work map skill was re-enabled: %v", err)
			}
			if !containsString(synced, disabled) {
				t.Fatalf("synced = %v, missing %q", synced, disabled)
			}
		})
	}
}

func TestSyncWorkMapSkillsPreservesMemorySkills(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	sourceDir := t.TempDir()
	writeTestSkill(t, sourceDir, "work-map", "work-map-v2")
	writeTestSkill(t, sourceDir, "lark-shared", "shared-v2")
	writeManagedMemorySkillsManifest(t, sourceDir, "work-map")
	legacySkills := []string{
		"lark-memory", "memory-get", "graph-search", "memory-list", "memory-graph-query", "memory-graph-range",
		"memory-graph-one-hop", "memory-graph-search", "memory-writing-style",
	}
	for _, root := range []string{".agents", ".codex"} {
		for _, skill := range legacySkills {
			writeTestSkill(t, filepath.Join(home, root), skill, "retired-"+skill)
		}
	}
	writeTestSkill(t, filepath.Join(home, ".codex"), "work-map", "duplicate")
	writeTestSkill(t, filepath.Join(home, ".agents"), "unrelated-skill", "unrelated")

	synced, archived, warning := syncMemorySkillsPreservingState(sourceDir)
	if warning != "" {
		t.Fatalf("sync warning = %q", warning)
	}
	agentsRoot := filepath.Join(home, ".agents", "skills")
	codexRoot := filepath.Join(home, ".codex", "skills")
	current := filepath.Join(agentsRoot, "work-map")
	assertFileContent(t, filepath.Join(current, "SKILL.md"), "work-map-v2")
	if !containsString(synced, current) {
		t.Fatalf("synced = %v, missing %q", synced, current)
	}
	assertFileContent(t, filepath.Join(agentsRoot, "unrelated-skill", "SKILL.md"), "unrelated")
	for _, root := range []string{agentsRoot, codexRoot} {
		for _, skill := range legacySkills {
			assertFileContent(t, filepath.Join(root, skill, "SKILL.md"), "retired-"+skill)
		}
	}
	target := filepath.Join(codexRoot, ".disabled", "lark-work-map-cli-duplicates", "work-map")
	if len(archived) != 1 || archived[0] != target {
		t.Fatalf("archived = %v, want only the work map duplicate", archived)
	}
	assertFileContent(t, filepath.Join(target, "SKILL.md"), "duplicate")
}

func TestReadManagedMemorySkillsRejectsInvalidManifest(t *testing.T) {
	sourceDir := t.TempDir()
	writeTestSkill(t, sourceDir, "work-map", "memory")
	writeManagedMemorySkillsManifest(t, sourceDir, "work-map", "../escape")

	if _, err := readManagedMemorySkills(sourceDir); err == nil || !strings.Contains(err.Error(), "invalid managed Memory skill") {
		t.Fatalf("readManagedMemorySkills() error = %v, want invalid managed skill", err)
	}
}

func TestSyncWorkMapSkillsRejectsOtherManagedSkills(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	sourceDir := t.TempDir()
	writeTestSkill(t, sourceDir, "work-map", "work map")
	writeTestSkill(t, sourceDir, "future-memory-skill", "future")
	writeTestSkill(t, sourceDir, "lark-shared", "shared")
	writeManagedMemorySkillsManifest(t, sourceDir, "work-map", "future-memory-skill")

	synced, archived, warning := syncMemorySkillsPreservingState(sourceDir)
	if !strings.Contains(warning, "only the work-map skill") || len(archived) != 0 || len(synced) != 0 {
		t.Fatalf("sync warning = %q, archived = %v", warning, archived)
	}
}

func TestArchiveCodexMemorySkillDuplicatesPreservesExistingArchive(t *testing.T) {
	home := t.TempDir()
	active := filepath.Join(home, ".codex", "skills", "memory-list")
	existingArchive := filepath.Join(home, ".codex", "skills", ".disabled", "lark-work-map-cli-duplicates", "memory-list")
	if err := os.MkdirAll(active, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(existingArchive, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(active, "SKILL.md"), []byte("active-copy"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(existingArchive, "SKILL.md"), []byte("old-archive"), 0o644); err != nil {
		t.Fatal(err)
	}

	archived, warnings := archiveCodexMemorySkillDuplicates(home, []string{"memory-list"})
	if len(warnings) != 0 {
		t.Fatalf("warnings = %#v", warnings)
	}
	want := existingArchive + ".1"
	if len(archived) != 1 || archived[0] != want {
		t.Fatalf("archived = %#v, want [%q]", archived, want)
	}
	assertFileContent(t, filepath.Join(existingArchive, "SKILL.md"), "old-archive")
	assertFileContent(t, filepath.Join(want, "SKILL.md"), "active-copy")
}

func TestMemoryGoBinaryCandidatesIncludeCellarBeforePath(t *testing.T) {
	oldReadDir := memoryGoReadDir
	oldLookPath := execLookPath
	t.Cleanup(func() {
		memoryGoReadDir = oldReadDir
		execLookPath = oldLookPath
	})
	entriesDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(entriesDir, "1.24.1"), 0o755); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(entriesDir)
	if err != nil {
		t.Fatal(err)
	}
	memoryGoReadDir = func(path string) ([]os.DirEntry, error) {
		switch path {
		case "/opt/homebrew/Cellar/go":
			return entries, nil
		default:
			return nil, nil
		}
	}
	execLookPath = func(name string) (string, error) {
		if name != "go" {
			return "", fmt.Errorf("unexpected binary %q", name)
		}
		return "/broken/asdf/shims/go", nil
	}

	got := memoryGoBinaryCandidates("/custom/go")
	cellarIndex := indexOfString(got, "/opt/homebrew/Cellar/go/1.24.1/libexec/bin/go")
	pathIndex := indexOfString(got, "/broken/asdf/shims/go")
	if len(got) == 0 || got[0] != "/custom/go" || cellarIndex < 0 || pathIndex < 0 || cellarIndex >= pathIndex {
		t.Fatalf("memoryGoBinaryCandidates() = %#v, want explicit first and Cellar before PATH", got)
	}
}

func TestSelectGoBinaryFromCandidatesSkipsBrokenAndOldVersions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX shell scripts")
	}
	dir := t.TempDir()
	oldGo := filepath.Join(dir, "go-old")
	newGo := filepath.Join(dir, "go-new")
	if err := os.WriteFile(oldGo, []byte("#!/bin/sh\necho 'go version go1.22.9 darwin/arm64'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newGo, []byte("#!/bin/sh\necho 'go version go1.24.1 darwin/arm64'\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := selectGoBinaryFromCandidates([]string{filepath.Join(dir, "missing"), oldGo, newGo})
	if err != nil {
		t.Fatalf("selectGoBinaryFromCandidates() error = %v", err)
	}
	if got != newGo {
		t.Fatalf("selectGoBinaryFromCandidates() = %q, want %q", got, newGo)
	}
	if _, err := selectGoBinaryFromCandidates([]string{oldGo}); err == nil ||
		!strings.Contains(err.Error(), "set GO_BIN to an absolute Go binary path") {
		t.Fatalf("old-only selectGoBinaryFromCandidates() error = %v, want actionable GO_BIN hint", err)
	}
}

func TestMemoryGoVersionSupported(t *testing.T) {
	tests := []struct {
		output string
		want   bool
	}{
		{output: "go version go1.22.9 darwin/arm64", want: false},
		{output: "go version go1.23.0 darwin/arm64", want: true},
		{output: "go version go1.24.1 darwin/arm64", want: true},
		{output: "go version go2.0.0 darwin/arm64", want: true},
		{output: "unexpected", want: false},
	}
	for _, test := range tests {
		if got := memoryGoVersionSupported(test.output); got != test.want {
			t.Errorf("memoryGoVersionSupported(%q) = %t, want %t", test.output, got, test.want)
		}
	}
}

func TestSyncMemoryControlInstallsMemoryctlCopy(t *testing.T) {
	sourceDir := t.TempDir()
	scriptDir := filepath.Join(sourceDir, "scripts")
	if err := os.MkdirAll(scriptDir, 0o755); err != nil {
		t.Fatalf("mkdir scripts dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(scriptDir, "workmapctl.sh"), []byte("#!/bin/sh\necho ok\n"), 0o644); err != nil {
		t.Fatalf("write workmapctl source: %v", err)
	}

	got, err := syncMemoryControl(sourceDir)
	if err != nil {
		t.Fatalf("syncMemoryControl() error: %v", err)
	}
	want := filepath.Join(sourceDir, "bin", "workmapctl")
	if got != want {
		t.Fatalf("control path = %q, want %q", got, want)
	}
	info, err := os.Stat(want)
	if err != nil {
		t.Fatalf("stat installed workmapctl: %v", err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Fatalf("workmapctl mode = %v, want 0755", info.Mode().Perm())
	}
	assertFileContent(t, want, "#!/bin/sh\necho ok\n")
}

func TestVerifyBinaryLookPath(t *testing.T) {
	t.Setenv("LARKSUITE_CLI_CONFIG_DIR", t.TempDir())
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX shell script")
	}

	dir := t.TempDir()
	bin := filepath.Join(dir, "lark-cli")
	script := "#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo \"lark-cli version 2.1.0\"; exit 0; fi\nexit 12\n"
	if err := os.WriteFile(bin, []byte(script), 0755); err != nil {
		t.Fatalf("write test binary: %v", err)
	}

	mock := &lookPathMock{result: bin}
	mock.install("lark-cli")
	t.Cleanup(mock.restore)

	if err := New().VerifyBinary("2.1.0"); err != nil {
		t.Fatalf("VerifyBinary(2.1.0) error = %v, want nil", err)
	}

	if err := New().VerifyBinary("3.0.0"); err == nil {
		t.Fatal("VerifyBinary(mismatched) expected error, got nil")
	}

	// Regression: version must match exactly (not substring / prefix).
	if err := New().VerifyBinary("0.0"); err == nil {
		t.Fatal("VerifyBinary(substring-style mismatch) expected error, got nil")
	}
	if err := New().VerifyBinary("12.1.0"); err == nil {
		t.Fatal("VerifyBinary(prefix-style mismatch) expected error, got nil")
	}
}

func TestVerifyBinaryLookPathNotFound(t *testing.T) {
	t.Setenv("LARKSUITE_CLI_CONFIG_DIR", t.TempDir())
	mock := &lookPathMock{result: "", resultErr: fmt.Errorf("not found")}
	mock.install("lark-cli")
	t.Cleanup(mock.restore)

	oldFS := vfs.DefaultFS
	t.Cleanup(func() { vfs.DefaultFS = oldFS })
	// Without this, VerifyBinary would fall back to the real test binary, which
	// is not a lark-cli --version implementation.
	vfs.DefaultFS = executableTestFS{exe: filepath.Join(t.TempDir(), "missing-lark-cli")}

	if err := New().VerifyBinary("2.0.0"); err == nil {
		t.Fatal("VerifyBinary(not-found) expected error, got nil")
	}
}

func TestVerifyBinaryFallbackExecutableWhenNotOnPath(t *testing.T) {
	t.Setenv("LARKSUITE_CLI_CONFIG_DIR", t.TempDir())
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX shell script")
	}

	dir := t.TempDir()
	bin := filepath.Join(dir, "lark-cli-abs")
	script := "#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo \"lark-cli version 2.1.0\"; exit 0; fi\nexit 12\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatalf("write test binary: %v", err)
	}

	mock := &lookPathMock{result: "", resultErr: fmt.Errorf("not on PATH")}
	mock.install("lark-cli")
	t.Cleanup(mock.restore)

	oldFS := vfs.DefaultFS
	t.Cleanup(func() { vfs.DefaultFS = oldFS })
	vfs.DefaultFS = executableTestFS{exe: bin}

	if err := New().VerifyBinary("2.1.0"); err != nil {
		t.Fatalf("VerifyBinary(fallback executable) error = %v, want nil", err)
	}
}

func TestVerifyBinaryEmptyOutput(t *testing.T) {
	t.Setenv("LARKSUITE_CLI_CONFIG_DIR", t.TempDir())
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX shell script")
	}

	dir := t.TempDir()
	bin := filepath.Join(dir, "lark-cli")
	script := "#!/bin/sh\necho\nexit 0\n"
	if err := os.WriteFile(bin, []byte(script), 0755); err != nil {
		t.Fatalf("write test binary: %v", err)
	}

	mock := &lookPathMock{result: bin}
	mock.install("lark-cli")
	t.Cleanup(mock.restore)

	if err := New().VerifyBinary("2.0.0"); err == nil {
		t.Fatal("VerifyBinary(empty output) expected error, got nil")
	}
}

func writeTestSkill(t *testing.T, sourceDir, name, content string) {
	t.Helper()
	dir := filepath.Join(sourceDir, "skills", name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir test skill %s: %v", name, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatalf("write test skill %s: %v", name, err)
	}
}

func writeManagedMemorySkillsManifest(t *testing.T, sourceDir string, skills ...string) {
	t.Helper()
	path := filepath.Join(sourceDir, "skills", memoryManagedSkillsFile)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir managed skills manifest dir: %v", err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(skills, "\n")+"\n"), 0o644); err != nil {
		t.Fatalf("write managed skills manifest: %v", err)
	}
}

func indexOfString(items []string, want string) int {
	for index, item := range items {
		if item == want {
			return index
		}
	}
	return -1
}

func assertFileContent(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if string(data) != want {
		t.Fatalf("%s = %q, want %q", path, data, want)
	}
}

func containsString(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

func TestSkillsCommandsUseExpectedArgs(t *testing.T) {
	tests := []struct {
		name string
		run  func(*Updater) *NpmResult
		want string
	}{
		{
			name: "list official primary",
			run: func(u *Updater) *NpmResult {
				return u.runSkillsListOfficial("https://open.feishu.cn")
			},
			want: "-y skills add https://open.feishu.cn --list",
		},
		{
			name: "list global",
			run: func(u *Updater) *NpmResult {
				return u.runSkillsListGlobal()
			},
			want: "-y skills ls -g",
		},
		{
			name: "list global json",
			run: func(u *Updater) *NpmResult {
				return u.ListGlobalSkillsJSON()
			},
			want: "-y skills ls -g --json",
		},
		{
			name: "install skill primary",
			run: func(u *Updater) *NpmResult {
				return u.runSkillsInstall("https://open.feishu.cn", []string{"lark-mail"})
			},
			want: "-y skills add https://open.feishu.cn -s lark-mail -g -y",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if runtime.GOOS == "windows" {
				t.Skip("uses a POSIX shell script")
			}
			dir := t.TempDir()
			script := filepath.Join(dir, "npx")
			logPath := filepath.Join(dir, "npx.log")
			if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s\\n' \"$*\" >> \""+logPath+"\"\nexit 0\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

			result := tt.run(New())
			if result.Err != nil {
				t.Fatalf("command err = %v, want nil", result.Err)
			}
			raw, err := os.ReadFile(logPath)
			if err != nil {
				t.Fatal(err)
			}
			if strings.TrimSpace(string(raw)) != tt.want {
				t.Fatalf("args = %q, want %q", strings.TrimSpace(string(raw)), tt.want)
			}
		})
	}
}

func TestListOfficialSkillsIndexSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"skills":[{"name":"lark-calendar"}]}`)
	}))
	defer server.Close()

	oldURL := officialSkillsIndexURL
	officialSkillsIndexURL = server.URL
	t.Cleanup(func() { officialSkillsIndexURL = oldURL })

	result := New().ListOfficialSkillsIndex()
	if result.Err != nil {
		t.Fatalf("ListOfficialSkillsIndex() err = %v, want nil", result.Err)
	}
	if got := result.Stdout.String(); !strings.Contains(got, "lark-calendar") {
		t.Fatalf("ListOfficialSkillsIndex() stdout = %q, want skill JSON", got)
	}
}

func TestListOfficialSkillsIndexHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	}))
	defer server.Close()

	oldURL := officialSkillsIndexURL
	officialSkillsIndexURL = server.URL
	t.Cleanup(func() { officialSkillsIndexURL = oldURL })

	result := New().ListOfficialSkillsIndex()
	if result.Err == nil || !strings.Contains(result.Err.Error(), "HTTP 404") {
		t.Fatalf("ListOfficialSkillsIndex() err = %v, want HTTP 404", result.Err)
	}
}

func TestListOfficialSkillsIndexBodyTooLarge(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, strings.Repeat("x", skillsIndexMaxBodySize+1))
	}))
	defer server.Close()

	oldURL := officialSkillsIndexURL
	officialSkillsIndexURL = server.URL
	t.Cleanup(func() { officialSkillsIndexURL = oldURL })

	result := New().ListOfficialSkillsIndex()
	if result.Err == nil || !strings.Contains(result.Err.Error(), "exceeds") {
		t.Fatalf("ListOfficialSkillsIndex() err = %v, want exceeds", result.Err)
	}
	if result.Stdout.Len() != 0 {
		t.Fatalf("ListOfficialSkillsIndex() stdout len = %d, want 0", result.Stdout.Len())
	}
}

func TestListOfficialSkillsIndexTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		fmt.Fprint(w, `{"skills":[{"name":"lark-calendar"}]}`)
	}))
	defer server.Close()

	oldURL := officialSkillsIndexURL
	oldTimeout := skillsIndexFetchTimeout
	officialSkillsIndexURL = server.URL
	skillsIndexFetchTimeout = 50 * time.Millisecond
	t.Cleanup(func() {
		officialSkillsIndexURL = oldURL
		skillsIndexFetchTimeout = oldTimeout
	})

	result := New().ListOfficialSkillsIndex()
	var netErr net.Error
	if result.Err == nil || (!errors.Is(result.Err, context.DeadlineExceeded) && !(errors.As(result.Err, &netErr) && netErr.Timeout())) {
		t.Fatalf("ListOfficialSkillsIndex() err = %v, want timeout error", result.Err)
	}
}

func TestListOfficialSkillsIndexRejectsNonHTTPSRedirect(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.com/skills.json", http.StatusFound)
	}))
	defer server.Close()

	oldURL := officialSkillsIndexURL
	officialSkillsIndexURL = server.URL
	t.Cleanup(func() { officialSkillsIndexURL = oldURL })

	result := New().ListOfficialSkillsIndex()
	if result.Err == nil || !strings.Contains(result.Err.Error(), "non-HTTPS") {
		t.Fatalf("ListOfficialSkillsIndex() err = %v, want non-HTTPS redirect", result.Err)
	}
}

func TestListOfficialSkillsIndexUsesOverride(t *testing.T) {
	result := (&Updater{SkillsIndexFetchOverride: func() *NpmResult {
		r := &NpmResult{}
		r.Stdout.WriteString(`{"skills":[{"name":"override-skill"}]}`)
		return r
	}}).ListOfficialSkillsIndex()
	if result.Err != nil {
		t.Fatalf("ListOfficialSkillsIndex() err = %v, want nil", result.Err)
	}
	if !strings.Contains(result.Stdout.String(), "override-skill") {
		t.Fatalf("ListOfficialSkillsIndex() stdout = %q, want override result", result.Stdout.String())
	}
}

func TestListOfficialSkillsFallsBack(t *testing.T) {
	called := []string{}
	updater := &Updater{
		SkillsCommandOverride: func(args ...string) *NpmResult {
			called = append(called, strings.Join(args, " "))
			r := &NpmResult{}
			if strings.Contains(strings.Join(args, " "), "https://open.feishu.cn") {
				r.Err = fmt.Errorf("primary failed")
				return r
			}
			r.Stdout.WriteString("lark-calendar\n")
			return r
		},
	}

	result := updater.ListOfficialSkills()
	if result.Err != nil {
		t.Fatalf("ListOfficialSkills() err = %v, want nil", result.Err)
	}
	if len(called) != 2 {
		t.Fatalf("called %d commands, want 2: %#v", len(called), called)
	}
	if !strings.Contains(called[1], "larksuite/cli --list") {
		t.Fatalf("fallback call = %q, want larksuite/cli --list", called[1])
	}
}
