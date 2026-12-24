// Copyright IBM Corp. 2017, 2026
// SPDX-License-Identifier: MPL-2.0

package archive

import (
	"errors"
	"io"
	"os"
)

// createTempOutputFile creates a temporary file outside of any source directory
// that the archive is written to before being moved to its final output path.
// This prevents the output file from being picked up while walking a source
// directory that contains output_path (see
// https://github.com/hashicorp/terraform-provider-archive/issues/173).
func createTempOutputFile() (*os.File, error) {
	return os.CreateTemp("", "terraform-provider-archive-*")
}

// moveTempOutputFile moves the temporary archive file at tempPath to outputPath.
// If a file already exists at outputPath, its contents are replaced in place so
// that its permissions (and any symlink) are preserved, matching the behaviour
// of os.Create. Otherwise the file is renamed, falling back to a copy when the
// temporary directory is on a different filesystem, and the new file is given
// the permissions os.Create would have used.
func moveTempOutputFile(tempPath, outputPath string) error {
	_, err := os.Lstat(outputPath)
	switch {
	case err == nil:
		return copyTempOutputFile(tempPath, outputPath, 0)
	case !errors.Is(err, os.ErrNotExist):
		return err
	}

	mode, err := defaultCreateFileMode()
	if err != nil {
		return err
	}
	if err := os.Chmod(tempPath, mode); err != nil {
		return err
	}
	if err := os.Rename(tempPath, outputPath); err != nil {
		return copyTempOutputFile(tempPath, outputPath, mode)
	}
	return nil
}

// copyTempOutputFile copies tempPath to outputPath and removes tempPath. A zero
// mode leaves the permissions of an existing outputPath unchanged.
func copyTempOutputFile(tempPath, outputPath string, mode os.FileMode) (err error) {
	src, err := os.Open(tempPath)
	if err != nil {
		return err
	}
	defer src.Close()

	flags := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	if mode == 0 {
		mode = 0o666
	}
	dst, err := os.OpenFile(outputPath, flags, mode)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := dst.Close(); err == nil {
			err = cerr
		}
	}()

	if _, err := io.Copy(dst, src); err != nil {
		return err
	}
	return nil
}

// defaultCreateFileMode returns the permissions a new file created with
// os.Create receives, i.e. 0666 masked by the process umask.
func defaultCreateFileMode() (os.FileMode, error) {
	f, err := os.CreateTemp("", "terraform-provider-archive-mode-*")
	if err != nil {
		return 0, err
	}
	name := f.Name()
	f.Close()
	if err := os.Remove(name); err != nil {
		return 0, err
	}

	f, err = os.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return 0, err
	}
	defer os.Remove(name)
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		return 0, err
	}
	return fi.Mode().Perm(), nil
}
