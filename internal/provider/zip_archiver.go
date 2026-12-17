// Copyright IBM Corp. 2017, 2026
// SPDX-License-Identifier: MPL-2.0

package archive

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"github.com/bmatcuk/doublestar/v4"
)

type ZipArchiver struct {
	filepath       string
	outputFileMode string // Default value "" means unset
	filewriter     *os.File
	writer         *zip.Writer
	// err records the first failure while writing an entry so that close can
	// discard the partially written archive instead of leaving a truncated but
	// otherwise valid looking zip file behind.
	err error
}

func NewZipArchiver(filepath string) Archiver {
	return &ZipArchiver{
		filepath: filepath,
	}
}

func (a *ZipArchiver) ArchiveContent(content []byte, infilename string) error {
	if err := a.open(); err != nil {
		return err
	}
	defer a.close()

	f, err := a.writer.Create(filepath.ToSlash(infilename))
	if err != nil {
		return err
	}

	_, err = f.Write(content)
	return err
}

func (a *ZipArchiver) ArchiveFile(infilename string) error {
	fi, err := assertValidFile(infilename)
	if err != nil {
		return err
	}

	// Open the source before creating the archive so that an unreadable source
	// leaves no output file behind, and stream the contents instead of reading
	// the whole file into memory.
	src, err := os.Open(infilename)
	if err != nil {
		return err
	}
	defer src.Close()

	if err := a.open(); err != nil {
		return err
	}
	defer a.close()

	fh, err := zip.FileInfoHeader(fi)
	if err != nil {
		return fmt.Errorf("error creating file header: %s", err)
	}
	fh.Name = filepath.ToSlash(fi.Name())
	fh.Method = zip.Deflate
	//nolint:staticcheck // This is required as fh.SetModTime has been deprecated since Go 1.10 and using fh.Modified alone isn't enough when using a zero value
	fh.SetModTime(time.Time{})

	if a.outputFileMode != "" {
		filemode, err := strconv.ParseUint(a.outputFileMode, 0, 32)
		if err != nil {
			return fmt.Errorf("error parsing output_file_mode value: %s", a.outputFileMode)
		}
		fh.SetMode(os.FileMode(filemode))
	}

	return a.writeEntry(fh, src)
}

// writeEntry adds a single file entry to the archive, streaming src into it.
// Streaming keeps the memory footprint of the archiver independent of the size
// of the file being archived.
func (a *ZipArchiver) writeEntry(fh *zip.FileHeader, src io.Reader) error {
	f, err := a.writer.CreateHeader(fh)
	if err != nil {
		a.err = fmt.Errorf("error creating file inside archive: %s", err)
		return a.err
	}

	if _, err := io.Copy(f, src); err != nil {
		a.err = err
		return err
	}

	return nil
}

func checkMatch(fileName string, excludes []string) (value bool, err error) {
	for _, exclude := range excludes {
		if exclude == "" {
			continue
		}

		match, err := doublestar.PathMatch(exclude, fileName)
		if err != nil {
			return false, err
		}

		if match {
			return true, nil
		}
	}
	return false, nil
}

func (a *ZipArchiver) ArchiveDir(indirname string, opts ArchiveDirOpts) error {
	err := assertValidDir(indirname)
	if err != nil {
		return err
	}

	// ensure exclusions are OS compatible paths
	for i := range opts.Excludes {
		opts.Excludes[i] = filepath.FromSlash(opts.Excludes[i])
	}

	// Determine whether an empty archive would be generated.
	isArchiveEmpty := true

	err = filepath.Walk(indirname, a.createWalkFunc("", indirname, opts, &isArchiveEmpty, true))
	if err != nil {
		return err
	}

	// Return an error if an empty archive would be generated.
	if isArchiveEmpty {
		return fmt.Errorf("archive has not been created as it would be empty")
	}

	if err := a.open(); err != nil {
		return err
	}
	defer a.close()

	return filepath.Walk(indirname, a.createWalkFunc("", indirname, opts, &isArchiveEmpty, false))
}

func (a *ZipArchiver) createWalkFunc(basePath, indirname string, opts ArchiveDirOpts, isArchiveEmpty *bool, dryRun bool) func(path string, info os.FileInfo, err error) error {
	return func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return fmt.Errorf("error encountered during file walk: %s", err)
		}

		relname, err := filepath.Rel(indirname, path)
		if err != nil {
			return fmt.Errorf("error relativizing file for archival: %s", err)
		}

		archivePath := filepath.Join(basePath, relname)

		isMatch, err := checkMatch(archivePath, opts.Excludes)
		if err != nil {
			return fmt.Errorf("error checking excludes matches: %w", err)
		}

		if info.IsDir() {
			if isMatch {
				return filepath.SkipDir
			}
			return nil
		}

		if isMatch {
			return nil
		}

		if info.Mode()&os.ModeSymlink == os.ModeSymlink {
			realPath, err := filepath.EvalSymlinks(path)
			if err != nil {
				return err
			}

			realInfo, err := os.Stat(realPath)
			if err != nil {
				return err
			}

			if realInfo.IsDir() {
				if !opts.ExcludeSymlinkDirectories {
					return filepath.Walk(realPath, a.createWalkFunc(archivePath, realPath, opts, isArchiveEmpty, dryRun))
				} else {
					return filepath.SkipDir
				}
			}

			info = realInfo
		}

		*isArchiveEmpty = false

		if dryRun {
			return nil
		}

		fh, err := zip.FileInfoHeader(info)
		if err != nil {
			return fmt.Errorf("error creating file header: %s", err)
		}
		fh.Name = filepath.ToSlash(archivePath)
		fh.Method = zip.Deflate
		// fh.Modified alone isn't enough when using a zero value
		//nolint:staticcheck
		fh.SetModTime(time.Time{})

		if a.outputFileMode != "" {
			filemode, err := strconv.ParseUint(a.outputFileMode, 0, 32)
			if err != nil {
				return fmt.Errorf("error parsing output_file_mode value: %s", a.outputFileMode)
			}
			fh.SetMode(os.FileMode(filemode))
		}

		// Open the source before adding the entry so that an unreadable file
		// does not leave an empty entry behind, and stream its contents so the
		// whole file is never held in memory.
		src, err := os.Open(path)
		if err != nil {
			return fmt.Errorf("error reading file for archival: %s", err)
		}
		defer src.Close()

		return a.writeEntry(fh, src)
	}
}

func (a *ZipArchiver) ArchiveMultiple(content map[string][]byte) error {
	if err := a.open(); err != nil {
		return err
	}
	defer a.close()

	// Ensure files are processed in the same order so hashes don't change
	keys := make([]string, len(content))
	i := 0
	for k := range content {
		keys[i] = k
		i++
	}
	sort.Strings(keys)

	for _, filename := range keys {
		f, err := a.writer.Create(filepath.ToSlash(filename))
		if err != nil {
			return err
		}
		_, err = f.Write(content[filename])
		if err != nil {
			return err
		}
	}
	return nil
}

func (a *ZipArchiver) SetOutputFileMode(outputFileMode string) {
	a.outputFileMode = outputFileMode
}

func (a *ZipArchiver) open() error {
	f, err := os.Create(a.filepath)
	if err != nil {
		return err
	}
	a.filewriter = f
	a.writer = zip.NewWriter(f)
	return nil
}

func (a *ZipArchiver) close() {
	if a.writer != nil {
		a.writer.Close()
		a.writer = nil
	}
	if a.filewriter != nil {
		a.filewriter.Close()
		a.filewriter = nil
	}

	// A partially written archive must not be left behind: the previous
	// buffering implementation never created the output file when the source
	// could not be read, so a failed write discards the archive as well.
	if a.err != nil && a.filepath != "" {
		_ = os.Remove(a.filepath)
	}
}
