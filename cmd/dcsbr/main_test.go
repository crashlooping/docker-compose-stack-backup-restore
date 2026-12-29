package main

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"testing"

	"github.com/crashlooping/docker-compose-stack-backup-restore/internal/archive"
	"github.com/crashlooping/docker-compose-stack-backup-restore/internal/docker"
)

func TestBuildVersion(t *testing.T) {
	module := &debug.BuildInfo{Main: debug.Module{Version: "v1.2.3"}}
	for _, tt := range []struct {
		override string
		info     *debug.BuildInfo
		want     string
	}{
		{"v2.0.0", module, "v2.0.0"},
		{"", module, "v1.2.3"},
		{"", &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, "dev"},
		{"", &debug.BuildInfo{}, "dev"},
		{"", nil, "dev"},
	} {
		if got := buildVersion(tt.override, tt.info); got != tt.want {
			t.Errorf("buildVersion(%q, %v) = %q, want %q", tt.override, tt.info, got, tt.want)
		}
	}
}

func TestFindComposeFile(t *testing.T) {
	dir := t.TempDir()
	composeYml := filepath.Join(dir, "docker-compose.yml")
	composeYaml := filepath.Join(dir, "docker-compose.yaml")
	os.WriteFile(composeYml, []byte("version: '3'"), 0o644)
	file, err := docker.FindComposeFile(dir)
	if err != nil || file != "docker-compose.yml" {
		t.Errorf("Expected docker-compose.yml, got %v, err: %v", file, err)
	}
	os.Remove(composeYml)
	os.WriteFile(composeYaml, []byte("version: '3'"), 0o644)
	file, err = docker.FindComposeFile(dir)
	if err != nil || file != "docker-compose.yaml" {
		t.Errorf("Expected docker-compose.yaml, got %v, err: %v", file, err)
	}
	os.Remove(composeYaml)
	file, err = docker.FindComposeFile(dir)
	if err != nil || file != "" {
		t.Errorf("Expected '', got %v, err: %v", file, err)
	}
}

func TestTarGzFolderAndZipFolder(t *testing.T) {
	src := t.TempDir()
	os.WriteFile(filepath.Join(src, "file1.txt"), []byte("hello world"), 0o644)
	os.Mkdir(filepath.Join(src, ".git"), 0o755)
	os.WriteFile(filepath.Join(src, ".git", "should_ignore.txt"), []byte("ignore me"), 0o644)
	dst := t.TempDir()
	tarPath := filepath.Join(dst, "test.tar.gz")
	zipPath := filepath.Join(dst, "test.zip")
	if err := archive.TarGzFolderWithVolumes(src, tarPath, nil); err != nil {
		t.Fatalf("TarGzFolderWithVolumes failed: %v", err)
	}
	if err := archive.ZipFolderWithVolumes(src, zipPath, nil); err != nil {
		t.Fatalf("ZipFolderWithVolumes failed: %v", err)
	}
	// Optionally, check that .git/should_ignore.txt is not in the archives (not implemented here)
}
