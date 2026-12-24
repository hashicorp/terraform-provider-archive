// Copyright IBM Corp. 2017, 2026
// SPDX-License-Identifier: MPL-2.0

package archive

import (
	"os"
	"path/filepath"
	"testing"
)

// Regression tests for https://github.com/hashicorp/terraform-provider-archive/issues/173.
func TestTarArchiver_Dir_OutputInsideSourceDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "baz.txt"), []byte("baz content"), 0644); err != nil {
		t.Fatal(err)
	}
	tarFilePath := filepath.Join(dir, "bar.tar.gz")

	archiver := NewTarGzArchiver(tarFilePath)
	if err := archiver.ArchiveDir(dir, ArchiveDirOpts{}); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	ensureTarContents(t, tarFilePath, map[string][]byte{
		"baz.txt": []byte("baz content"),
	})

	fi, err := os.Stat(tarFilePath)
	if err != nil {
		t.Fatalf("could not stat output: %s", err)
	}
	if fi.Mode().Perm() != 0644 {
		t.Errorf("unexpected output file mode, got %o, want %o", fi.Mode().Perm(), 0644)
	}
}

func TestTarArchiver_Dir_OutputInsideSourceDir_PreExisting(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "baz.txt"), []byte("baz content"), 0644); err != nil {
		t.Fatal(err)
	}
	tarFilePath := filepath.Join(dir, "bar.tar.gz")
	if err := os.WriteFile(tarFilePath, []byte("pre-existing content"), 0600); err != nil {
		t.Fatal(err)
	}

	archiver := NewTarGzArchiver(tarFilePath)
	if err := archiver.ArchiveDir(dir, ArchiveDirOpts{}); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	ensureTarContents(t, tarFilePath, map[string][]byte{
		"baz.txt":    []byte("baz content"),
		"bar.tar.gz": []byte("pre-existing content"),
	})

	fi, err := os.Stat(tarFilePath)
	if err != nil {
		t.Fatalf("could not stat output: %s", err)
	}
	if fi.Mode().Perm() != 0600 {
		t.Errorf("unexpected output file mode, got %o, want %o", fi.Mode().Perm(), 0600)
	}
}
