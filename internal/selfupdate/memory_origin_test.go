// Copyright (c) 2026 Lark Technologies Pte. Ltd.
// SPDX-License-Identifier: MIT

package selfupdate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLegacyWorkMapRecordWithoutEdition(t *testing.T) {
	source := t.TempDir()
	app := filepath.Join(t.TempDir(), "lark-memory-cli")
	if err := os.MkdirAll(app, 0o755); err != nil {
		t.Fatal(err)
	}
	mustRunMemoryGit(t, source, "init", "-b", "jhn_memory")
	if _, _, err := memoryUpdateSource(app, source); err == nil {
		t.Fatal("legacy directory without evidence was treated as a work map")
	}
	mustRunMemoryGit(t, app, "config", "--file", memoryInstallRecord, "install.sourceDir", source)
	mustRunMemoryGit(t, app, "config", "--file", memoryInstallRecord, "install.branch", workMapBranch)
	got, branch, err := memoryUpdateSource(app, source)
	if err != nil || got != source || branch != workMapBranch {
		t.Fatalf("legacy record = %q, %q, %v", got, branch, err)
	}
	mustRunMemoryGit(t, app, "config", "--file", memoryInstallRecord, "install.branch", "jhn_memory")
	if _, _, err := memoryUpdateSource(app, source); err == nil {
		t.Fatal("a generic Memory record was accepted as a legacy work map")
	}
	if err := writeWorkMapInstallRecord(app, source, workMapBranch); err != nil {
		t.Fatal(err)
	}
	if got := mustRunMemoryGit(t, app, "config", "--file", memoryInstallRecord, "--get", "install.edition"); strings.TrimSpace(got) != workMapEdition {
		t.Fatalf("edition = %q", got)
	}
}

func TestWorkMapUpdateMissingControllerKeepsBinary(t *testing.T) {
	source, app := t.TempDir(), t.TempDir()
	mustRunMemoryGit(t, source, "init", "-b", workMapBranch)
	mustRunMemoryGit(t, source, "config", "user.name", "Update test")
	mustRunMemoryGit(t, source, "config", "user.email", "test@example.invalid")
	writeTestSkill(t, source, memoryPrimarySkill, "map")
	writeManagedMemorySkillsManifest(t, source, memoryPrimarySkill)
	mustRunMemoryGit(t, source, "add", ".")
	mustRunMemoryGit(t, source, "commit", "-m", "release without controller")
	mustRunMemoryGit(t, source, "remote", "add", "origin", source)
	if err := writeWorkMapInstallRecord(app, source, workMapBranch); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(app, "lark-cli")
	if err := os.WriteFile(binary, []byte("old binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := New().UpdateWorkMapSource(WorkMapUpdateOptions{AppDir: app, SourceDir: source, WrapperPath: filepath.Join(t.TempDir(), "lark-work-map-cli")})
	if err == nil || !strings.Contains(err.Error(), "update controller") {
		t.Fatalf("missing controller error = %v", err)
	}
	assertFileContent(t, binary, "old binary")
}

func TestMigrateMemoryOrigin(t *testing.T) {
	tests := []struct {
		name   string
		origin string
		want   string
	}{
		{
			name:   "legacy SSH URL",
			origin: "git@code.byted.org:lark_search/larksuite-cli.git",
			want:   memoryDefaultRepoURL,
		},
		{
			name:   "legacy SSH URL without suffix",
			origin: "git@code.byted.org:lark_search/larksuite-cli",
			want:   memoryDefaultRepoURL,
		},
		{
			name:   "legacy HTTPS URL",
			origin: "https://code.byted.org/lark_search/larksuite-cli.git",
			want:   memoryDefaultRepoURL,
		},
		{
			name:   "custom fork remains unchanged",
			origin: "https://github.com/example/cli.git",
			want:   "https://github.com/example/cli.git",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			mustRunMemoryGit(t, dir, "init")
			mustRunMemoryGit(t, dir, "remote", "add", "origin", tt.origin)

			if err := migrateMemoryOrigin(dir); err != nil {
				t.Fatalf("migrateMemoryOrigin() error: %v", err)
			}
			got := strings.TrimSpace(mustRunMemoryGit(t, dir, "remote", "get-url", "origin"))
			if got != tt.want {
				t.Fatalf("origin = %q, want %q", got, tt.want)
			}
		})
	}
}

func mustRunMemoryGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := gitOutput(dir, memoryUpdateGitTimeout, args...)
	if err != nil {
		t.Fatalf("git %s: %v", strings.Join(args, " "), err)
	}
	return out
}

func TestMemoryUpdateSourceUsesInstalledBranch(t *testing.T) {
	source, app := t.TempDir(), t.TempDir()
	mustRunMemoryGit(t, source, "init", "-b", "jhn_memory")
	check := func(want string) {
		t.Helper()
		gotSource, branch, err := memoryUpdateSource(app, source)
		if err != nil || gotSource != source || branch != want {
			t.Fatalf("memoryUpdateSource = %q, %q, %v; want %q, %q", gotSource, branch, err, source, want)
		}
	}
	check(workMapBranch)
	mustRunMemoryGit(t, app, "config", "--file", memoryInstallRecord, "install.sourceDir", source)
	mustRunMemoryGit(t, app, "config", "--file", memoryInstallRecord, "install.edition", workMapEdition)
	mustRunMemoryGit(t, app, "config", "--file", memoryInstallRecord, "install.branch", workMapBranch)
	check(workMapBranch)
	mustRunMemoryGit(t, app, "config", "--file", memoryInstallRecord, "install.branch", "jhn_memory")
	if _, _, err := memoryUpdateSource(app, source); err == nil {
		t.Fatal("work map update accepted the Memory release branch")
	}
	mustRunMemoryGit(t, app, "config", "--file", memoryInstallRecord, "install.branch", workMapBranch)
	mustRunMemoryGit(t, app, "config", "--file", memoryInstallRecord, "install.edition", "memory")
	if _, _, err := memoryUpdateSource(app, source); err == nil {
		t.Fatal("work map update accepted a Memory installation record")
	}
	mustRunMemoryGit(t, app, "config", "--file", memoryInstallRecord, "install.edition", workMapEdition)
	mustRunMemoryGit(t, app, "config", "--file", memoryInstallRecord, "--unset", "install.branch")
	if _, _, err := memoryUpdateSource(app, source); err == nil {
		t.Fatal("incomplete install record silently selected another branch")
	}
}
