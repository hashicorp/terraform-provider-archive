// Copyright IBM Corp. 2017, 2026
// SPDX-License-Identifier: MPL-2.0

package archive

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestZipArchiver_Content(t *testing.T) {
	zipFilePath := filepath.Join(t.TempDir(), "archive-content.zip")

	archiver := NewZipArchiver(zipFilePath)
	if err := archiver.ArchiveContent([]byte("This is some content"), "content.txt"); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	ensureContents(t, zipFilePath, map[string][]byte{
		"content.txt": []byte("This is some content"),
	})
}

func TestZipArchiver_File(t *testing.T) {
	zipFilePath := filepath.Join(t.TempDir(), "archive-file.zip")

	archiver := NewZipArchiver(zipFilePath)
	if err := archiver.ArchiveFile("./test-fixtures/test-dir/test-file.txt"); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	ensureContents(t, zipFilePath, map[string][]byte{
		"test-file.txt": []byte("This is test content"),
	})
}

//nolint:usetesting
func TestZipArchiver_FileMode(t *testing.T) {
	file, err := os.CreateTemp("", "archive-file-mode-test.zip")
	if err != nil {
		t.Fatal(err)
	}

	var (
		zipFilePath = file.Name()
		toZipPath   = filepath.FromSlash("./test-fixtures/test-dir/test-file.txt")
	)

	stringArray := [5]string{"0444", "0644", "0666", "0744", "0777"}
	for _, element := range stringArray {
		archiver := NewZipArchiver(zipFilePath)
		archiver.SetOutputFileMode(element)
		if err := archiver.ArchiveFile(toZipPath); err != nil {
			t.Fatalf("unexpected error: %s", err)
		}

		ensureFileMode(t, zipFilePath, element)
	}
}

func TestZipArchiver_FileModified(t *testing.T) {
	var (
		zipFilePath = filepath.Join(t.TempDir(), "archive-file-modified.zip")
		toZipPath   = filepath.FromSlash("./test-fixtures/test-dir/test-file.txt")
	)

	var zipFunc = func() {
		archiver := NewZipArchiver(zipFilePath)
		if err := archiver.ArchiveFile(toZipPath); err != nil {
			t.Fatalf("unexpected error: %s", err)
		}
	}

	zipFunc()

	expectedContents, err := os.ReadFile(zipFilePath)
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	//touch file modified, in the future just in case of weird race issues
	newTime := time.Now().Add(1 * time.Hour)
	if err := os.Chtimes(toZipPath, newTime, newTime); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	zipFunc()

	actualContents, err := os.ReadFile(zipFilePath)
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	if !bytes.Equal(expectedContents, actualContents) {
		t.Fatalf("zip contents do not match, potentially a modified time issue")
	}
}

func TestZipArchiver_Dir(t *testing.T) {
	zipFilePath := filepath.Join(t.TempDir(), "archive-dir.zip")

	archiver := NewZipArchiver(zipFilePath)
	if err := archiver.ArchiveDir("./test-fixtures/test-dir/test-dir1", ArchiveDirOpts{}); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	ensureContents(t, zipFilePath, map[string][]byte{
		"file1.txt": []byte("This is file 1"),
		"file2.txt": []byte("This is file 2"),
		"file3.txt": []byte("This is file 3"),
	})
}

func TestZipArchiver_Dir_Exclude(t *testing.T) {
	zipFilePath := filepath.Join(t.TempDir(), "archive-dir-exclude.zip")

	archiver := NewZipArchiver(zipFilePath)
	if err := archiver.ArchiveDir("./test-fixtures/test-dir/test-dir1", ArchiveDirOpts{
		Excludes: []string{"file2.txt"},
	}); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	ensureContents(t, zipFilePath, map[string][]byte{
		"file1.txt": []byte("This is file 1"),
		"file3.txt": []byte("This is file 3"),
	})
}

func TestZipArchiver_Dir_Exclude_With_Directory(t *testing.T) {
	zipFilePath := filepath.Join(t.TempDir(), "archive-dir-exclude-dir.zip")

	archiver := NewZipArchiver(zipFilePath)
	if err := archiver.ArchiveDir("./test-fixtures/test-dir", ArchiveDirOpts{
		Excludes: []string{"test-dir1", "test-dir2/file2.txt"},
	}); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	ensureContents(t, zipFilePath, map[string][]byte{
		"test-dir2/file1.txt": []byte("This is file 1"),
		"test-dir2/file3.txt": []byte("This is file 3"),
		"test-file.txt":       []byte("This is test content"),
	})
}

func TestZipArchiver_Multiple(t *testing.T) {
	zipFilePath := filepath.Join(t.TempDir(), "archive-content.zip")

	content := map[string][]byte{
		"file1.txt": []byte("This is file 1"),
		"file2.txt": []byte("This is file 2"),
		"file3.txt": []byte("This is file 3"),
	}

	archiver := NewZipArchiver(zipFilePath)
	if err := archiver.ArchiveMultiple(content); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	ensureContents(t, zipFilePath, content)
}

func TestZipArchiver_Dir_With_Symlink_File(t *testing.T) {
	zipFilePath := filepath.Join(t.TempDir(), "archive-dir-with-symlink-file.zip")

	archiver := NewZipArchiver(zipFilePath)
	if err := archiver.ArchiveDir("./test-fixtures/test-dir-with-symlink-file", ArchiveDirOpts{}); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	ensureContents(t, zipFilePath, map[string][]byte{
		"test-file.txt":    []byte("This is test content"),
		"test-symlink.txt": []byte("This is test content"),
	})
}

func TestZipArchiver_Dir_DoNotExcludeSymlinkDirectories(t *testing.T) {
	zipFilePath := filepath.Join(t.TempDir(), "archive-dir-with-symlink-dir.zip")

	archiver := NewZipArchiver(zipFilePath)
	if err := archiver.ArchiveDir("./test-fixtures", ArchiveDirOpts{}); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	ensureContents(t, zipFilePath, map[string][]byte{
		"test-dir/test-dir1/file1.txt":                         []byte("This is file 1"),
		"test-dir/test-dir1/file2.txt":                         []byte("This is file 2"),
		"test-dir/test-dir1/file3.txt":                         []byte("This is file 3"),
		"test-dir/test-dir2/file1.txt":                         []byte("This is file 1"),
		"test-dir/test-dir2/file2.txt":                         []byte("This is file 2"),
		"test-dir/test-dir2/file3.txt":                         []byte("This is file 3"),
		"test-dir/test-file.txt":                               []byte("This is test content"),
		"test-dir-with-symlink-dir/test-symlink-dir/file1.txt": []byte("This is file 1"),
		"test-dir-with-symlink-dir/test-symlink-dir/file2.txt": []byte("This is file 2"),
		"test-dir-with-symlink-dir/test-symlink-dir/file3.txt": []byte("This is file 3"),
		"test-dir-with-symlink-file/test-file.txt":             []byte("This is test content"),
		"test-dir-with-symlink-file/test-symlink.txt":          []byte("This is test content"),
		"test-symlink-dir/file1.txt":                           []byte("This is file 1"),
		"test-symlink-dir/file2.txt":                           []byte("This is file 2"),
		"test-symlink-dir/file3.txt":                           []byte("This is file 3"),
		"test-symlink-dir-with-symlink-file/test-file.txt":     []byte("This is test content"),
		"test-symlink-dir-with-symlink-file/test-symlink.txt":  []byte("This is test content"),
	})
}

func TestZipArchiver_Dir_ExcludeSymlinkDirectories(t *testing.T) {
	zipFilePath := filepath.Join(t.TempDir(), "archive-dir-with-symlink-dir.zip")

	archiver := NewZipArchiver(zipFilePath)
	err := archiver.ArchiveDir("./test-fixtures", ArchiveDirOpts{
		ExcludeSymlinkDirectories: true,
	})

	if err != nil {
		t.Errorf("expected no error: %s", err)
	}
}

func TestZipArchiver_Dir_Exclude_DoNotExcludeSymlinkDirectories(t *testing.T) {
	zipFilePath := filepath.Join(t.TempDir(), "archive-dir-with-symlink-dir.zip")

	archiver := NewZipArchiver(zipFilePath)
	if err := archiver.ArchiveDir("./test-fixtures", ArchiveDirOpts{
		Excludes: []string{
			"test-symlink-dir/file1.txt",
			"test-symlink-dir-with-symlink-file/test-symlink.txt",
		},
	}); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	ensureContents(t, zipFilePath, map[string][]byte{
		"test-dir/test-dir1/file1.txt":                         []byte("This is file 1"),
		"test-dir/test-dir1/file2.txt":                         []byte("This is file 2"),
		"test-dir/test-dir1/file3.txt":                         []byte("This is file 3"),
		"test-dir/test-dir2/file1.txt":                         []byte("This is file 1"),
		"test-dir/test-dir2/file2.txt":                         []byte("This is file 2"),
		"test-dir/test-dir2/file3.txt":                         []byte("This is file 3"),
		"test-dir/test-file.txt":                               []byte("This is test content"),
		"test-dir-with-symlink-dir/test-symlink-dir/file1.txt": []byte("This is file 1"),
		"test-dir-with-symlink-dir/test-symlink-dir/file2.txt": []byte("This is file 2"),
		"test-dir-with-symlink-dir/test-symlink-dir/file3.txt": []byte("This is file 3"),
		"test-dir-with-symlink-file/test-file.txt":             []byte("This is test content"),
		"test-dir-with-symlink-file/test-symlink.txt":          []byte("This is test content"),
		"test-symlink-dir/file2.txt":                           []byte("This is file 2"),
		"test-symlink-dir/file3.txt":                           []byte("This is file 3"),
		"test-symlink-dir-with-symlink-file/test-file.txt":     []byte("This is test content"),
	})
}

func TestZipArchiver_Dir_Exclude_Glob_DoNotExcludeSymlinkDirectories(t *testing.T) {
	zipFilePath := filepath.Join(t.TempDir(), "archive-dir-with-symlink-dir.zip")

	archiver := NewZipArchiver(zipFilePath)
	if err := archiver.ArchiveDir("./test-fixtures", ArchiveDirOpts{
		Excludes: []string{
			"**/file1.txt",
			"**/file2.*",
			"test-dir-with-symlink-dir/test-symlink-dir",
			"test-symlink-dir-with-symlink-file/test-symlink.txt",
		},
	}); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	ensureContents(t, zipFilePath, map[string][]byte{
		"test-dir/test-dir1/file3.txt":                     []byte("This is file 3"),
		"test-dir/test-dir2/file3.txt":                     []byte("This is file 3"),
		"test-dir/test-file.txt":                           []byte("This is test content"),
		"test-dir-with-symlink-file/test-file.txt":         []byte("This is test content"),
		"test-dir-with-symlink-file/test-symlink.txt":      []byte("This is test content"),
		"test-symlink-dir/file3.txt":                       []byte("This is file 3"),
		"test-symlink-dir-with-symlink-file/test-file.txt": []byte("This is test content"),
	})
}

func TestZipArchiver_Dir_Exclude_ExcludeSymlinkDirectories(t *testing.T) {
	zipFilePath := filepath.Join(t.TempDir(), "archive-dir-with-symlink-dir.zip")

	archiver := NewZipArchiver(zipFilePath)
	err := archiver.ArchiveDir("./test-fixtures", ArchiveDirOpts{
		Excludes: []string{
			"test-dir/test-dir1/file1.txt",
			"test-symlink-dir-with-symlink-file/test-symlink.txt",
		},
		ExcludeSymlinkDirectories: true,
	})

	if err != nil {
		t.Errorf("expected no error: %s", err)
	}

	ensureContents(t, zipFilePath, map[string][]byte{
		"test-dir/test-dir1/file2.txt":                []byte("This is file 2"),
		"test-dir/test-dir1/file3.txt":                []byte("This is file 3"),
		"test-dir/test-dir2/file1.txt":                []byte("This is file 1"),
		"test-dir/test-dir2/file2.txt":                []byte("This is file 2"),
		"test-dir/test-dir2/file3.txt":                []byte("This is file 3"),
		"test-dir/test-file.txt":                      []byte("This is test content"),
		"test-dir-with-symlink-file/test-file.txt":    []byte("This is test content"),
		"test-dir-with-symlink-file/test-symlink.txt": []byte("This is test content"),
	})
}

func TestZipArchiver_Dir_Exclude_Glob_ExcludeSymlinkDirectories(t *testing.T) {
	zipFilePath := filepath.Join(t.TempDir(), "archive-dir-with-symlink-dir.zip")

	archiver := NewZipArchiver(zipFilePath)
	err := archiver.ArchiveDir("./test-fixtures", ArchiveDirOpts{
		Excludes: []string{
			"test-dir/test-dir1/file1.txt",
			"**/file[2-3].txt",
			"test-dir-with-symlink-file",
		},
		ExcludeSymlinkDirectories: true,
	})

	if err != nil {
		t.Errorf("expected no error: %s", err)
	}

	ensureContents(t, zipFilePath, map[string][]byte{
		"test-dir/test-dir2/file1.txt": []byte("This is file 1"),
		"test-dir/test-file.txt":       []byte("This is test content"),
	})
}

func TestZipArchiver_FileStreamed(t *testing.T) {
	// A payload large enough that it cannot fit in a single copy buffer, so a
	// regression back to reading the whole file into memory would be visible in
	// the archived contents rather than silently truncated.
	payload := make([]byte, 4<<20)
	seed := uint32(2463534242)
	for i := range payload {
		seed ^= seed << 13
		seed ^= seed >> 17
		seed ^= seed << 5
		payload[i] = byte(seed)
	}

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "large.bin")
	if err := os.WriteFile(srcPath, payload, 0o600); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	zipFilePath := filepath.Join(dir, "archive-large.zip")
	archiver := NewZipArchiver(zipFilePath)
	if err := archiver.ArchiveFile(srcPath); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	ensureContents(t, zipFilePath, map[string][]byte{
		"large.bin": payload,
	})
}

func TestZipArchiver_FileCopyError(t *testing.T) {
	zipFilePath := filepath.Join(t.TempDir(), "archive-copy-error.zip")

	archiver, ok := NewZipArchiver(zipFilePath).(*ZipArchiver)
	if !ok {
		t.Fatal("expected NewZipArchiver to return a *ZipArchiver")
	}
	if err := archiver.open(); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	// The source fails after handing over part of its contents, which used to
	// happen before anything was written to the archive.
	copyErr := archiver.writeEntry(&zip.FileHeader{
		Name:   "file.txt",
		Method: zip.Deflate,
	}, &failingReader{remaining: 4096})
	if copyErr == nil {
		t.Fatal("expected an error when the source fails mid-copy")
	}

	archiver.close()

	if _, err := os.Stat(zipFilePath); !os.IsNotExist(err) {
		t.Fatalf("expected the partially written archive to be removed, got: %v", err)
	}
}

// failingReader yields a fixed number of bytes and then fails.
type failingReader struct {
	remaining int
}

func (r *failingReader) Read(p []byte) (int, error) {
	if r.remaining <= 0 {
		return 0, errors.New("source failed mid-copy")
	}

	if len(p) > r.remaining {
		p = p[:r.remaining]
	}
	for i := range p {
		p[i] = 'x'
	}
	r.remaining -= len(p)

	return len(p), nil
}

func ensureContents(t *testing.T, zipfilepath string, wants map[string][]byte) {
	t.Helper()
	r, err := zip.OpenReader(zipfilepath)
	if err != nil {
		t.Fatalf("could not open zip file: %s", err)
	}
	defer r.Close()

	if len(r.File) != len(wants) {
		t.Errorf("mismatched file count, got %d, want %d", len(r.File), len(wants))
	}
	for _, cf := range r.File {
		ensureContent(t, wants, cf)
	}
}

func ensureContent(t *testing.T, wants map[string][]byte, got *zip.File) {
	t.Helper()
	want, ok := wants[got.Name]
	if !ok {
		t.Errorf("additional file in zip: %s", got.Name)
		return
	}

	r, err := got.Open()
	if err != nil {
		t.Errorf("could not open file: %s", err)
	}
	defer r.Close()
	gotContentBytes, err := io.ReadAll(r)
	if err != nil {
		t.Errorf("could not read file: %s", err)
	}

	wantContent := string(want)
	gotContent := string(gotContentBytes)
	if gotContent != wantContent {
		t.Errorf("mismatched content\ngot\n%s\nwant\n%s", gotContent, wantContent)
	}
}

func ensureFileMode(t *testing.T, zipfilepath string, outputFileMode string) {
	t.Helper()
	r, err := zip.OpenReader(zipfilepath)
	if err != nil {
		t.Fatalf("could not open zip file: %s", err)
	}
	defer r.Close()

	filemode, err := strconv.ParseUint(outputFileMode, 0, 32)
	if err != nil {
		t.Fatalf("error parsing outputFileMode value: %s", outputFileMode)
	}
	var osfilemode = os.FileMode(filemode)

	for _, cf := range r.File {
		if cf.FileInfo().IsDir() {
			continue
		}

		if cf.Mode() != osfilemode {
			t.Fatalf("Expected filemode \"%s\" but was \"%s\"", osfilemode, cf.Mode())
		}
	}
}
