// Copyright IBM Corp. 2017, 2026
// SPDX-License-Identifier: MPL-2.0

package archive

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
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

func TestZipArchiver_File_SameAsOutput(t *testing.T) {
	content := []byte("This is test content")

	source := filepath.Join(t.TempDir(), "source.txt")
	if err := os.WriteFile(source, content, 0644); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	outputPaths := []string{source}
	link := filepath.Join(t.TempDir(), "link.zip")
	if err := os.Symlink(source, link); err == nil {
		outputPaths = append(outputPaths, link)
	}

	for _, outputPath := range outputPaths {
		err := NewZipArchiver(outputPath).ArchiveFile(source)
		if err == nil || !strings.Contains(err.Error(), "refer to the same file") {
			t.Errorf("output %s: expected a same file error, got: %v", outputPath, err)
		}
	}

	got, err := os.ReadFile(source)
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}
	if !bytes.Equal(got, content) {
		t.Errorf("source file was modified, got: %s", got)
	}
}

func TestZipArchiver_File_SourceIsDir(t *testing.T) {
	previous := []byte("previous archive")

	zipFilePath := filepath.Join(t.TempDir(), "archive-file.zip")
	if err := os.WriteFile(zipFilePath, previous, 0644); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	if err := NewZipArchiver(zipFilePath).ArchiveFile(t.TempDir()); err == nil {
		t.Fatal("expected an error, got none")
	}

	got, err := os.ReadFile(zipFilePath)
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}
	if !bytes.Equal(got, previous) {
		t.Errorf("output file was modified, got: %s", got)
	}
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

func TestZipArchiver_Dir_OutputInsideSourceDir(t *testing.T) {
	sourceDir := t.TempDir()

	content := make([]byte, 1<<20)
	if _, err := rand.Read(content); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "a.bin"), content, 0644); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	zipFilePath := filepath.Join(sourceDir, "z-archive.zip")
	archiver := &ZipArchiver{filepath: zipFilePath}

	done := make(chan error, 1)
	go func() {
		done <- archiver.ArchiveDir(sourceDir, ArchiveDirOpts{})
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("unexpected error: %s", err)
		}
	case <-time.After(5 * time.Second):
		archiver.filewriter.Close()
		t.Fatalf("archive is being copied into itself: %v", <-done)
	}

	r, err := zip.OpenReader(zipFilePath)
	if err != nil {
		t.Fatalf("could not open zip file: %s", err)
	}
	defer r.Close()

	if len(r.File) != 2 {
		t.Fatalf("mismatched file count, got %d, want 2", len(r.File))
	}
	ensureContent(t, map[string][]byte{"a.bin": content}, r.File[0])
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

type failingReader struct {
	data []byte
	err  error
}

func (r *failingReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, r.err
	}
	n := copy(p, r.data)
	r.data = r.data[n:]
	return n, nil
}

func TestZipArchiver_CopyErrorDiscardsArchive(t *testing.T) {
	zipFilePath := filepath.Join(t.TempDir(), "archive-copy-error.zip")
	archiver := &ZipArchiver{filepath: zipFilePath}

	if err := archiver.open(); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	f, err := archiver.writer.Create("file.txt")
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	readErr := io.ErrUnexpectedEOF
	src := &failingReader{data: bytes.Repeat([]byte("x"), 64<<10), err: readErr}
	if err := archiver.copyEntry(f, src); err != readErr {
		t.Fatalf("expected %v, got %v", readErr, err)
	}
	archiver.close()

	if _, err := os.Stat(zipFilePath); !os.IsNotExist(err) {
		t.Fatalf("expected the partial archive to be removed, stat error: %v", err)
	}
}

func TestZipArchiver_Dir_UnreadableFileLeavesNoEntry(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("file permissions do not make the file unreadable")
	}

	sourceDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(sourceDir, "a.txt"), []byte("a"), 0644); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}
	unreadable := filepath.Join(sourceDir, "b.txt")
	if err := os.WriteFile(unreadable, []byte("b"), 0o000); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	zipFilePath := filepath.Join(t.TempDir(), "archive-dir-unreadable.zip")
	archiver := NewZipArchiver(zipFilePath)
	if err := archiver.ArchiveDir(sourceDir, ArchiveDirOpts{}); err == nil {
		t.Fatalf("expected an error for an unreadable file")
	}

	r, err := zip.OpenReader(zipFilePath)
	if err != nil {
		t.Fatalf("could not open zip file: %s", err)
	}
	defer r.Close()

	for _, f := range r.File {
		if f.Name == "b.txt" {
			t.Fatalf("unexpected entry for the unreadable file")
		}
	}
}
