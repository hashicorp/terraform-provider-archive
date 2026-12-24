// Copyright IBM Corp. 2017, 2026
// SPDX-License-Identifier: MPL-2.0

package archive

import (
	"os"
	"path/filepath"
	"testing"
)

// Regression tests for https://github.com/hashicorp/terraform-provider-archive/issues/173:
// when output_path is inside source_dir, the archive must not include an extra
// empty file named after the output, but a file that already existed at
// output_path before archiving must still be included with its original contents.
func TestZipArchiver_Dir_OutputInsideSourceDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "baz.txt"), []byte("baz content"), 0644); err != nil {
		t.Fatal(err)
	}
	zipFilePath := filepath.Join(dir, "bar.zip")

	archiver := NewZipArchiver(zipFilePath)
	if err := archiver.ArchiveDir(dir, ArchiveDirOpts{}); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	ensureContents(t, zipFilePath, map[string][]byte{
		"baz.txt": []byte("baz content"),
	})

	fi, err := os.Stat(zipFilePath)
	if err != nil {
		t.Fatalf("could not stat output: %s", err)
	}
	if fi.Mode().Perm() != 0644 {
		t.Errorf("unexpected output file mode, got %o, want %o", fi.Mode().Perm(), 0644)
	}
}

func TestZipArchiver_Dir_OutputInsideSourceDir_PreExisting(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "baz.txt"), []byte("baz content"), 0644); err != nil {
		t.Fatal(err)
	}
	zipFilePath := filepath.Join(dir, "bar.zip")
	if err := os.WriteFile(zipFilePath, []byte("pre-existing content"), 0600); err != nil {
		t.Fatal(err)
	}

	archiver := NewZipArchiver(zipFilePath)
	if err := archiver.ArchiveDir(dir, ArchiveDirOpts{}); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	ensureContents(t, zipFilePath, map[string][]byte{
		"baz.txt": []byte("baz content"),
		"bar.zip": []byte("pre-existing content"),
	})

	fi, err := os.Stat(zipFilePath)
	if err != nil {
		t.Fatalf("could not stat output: %s", err)
	}
	if fi.Mode().Perm() != 0600 {
		t.Errorf("unexpected output file mode, got %o, want %o", fi.Mode().Perm(), 0600)
	}
}
