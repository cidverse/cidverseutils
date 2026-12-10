package compress

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// TARCreate creates a tar archive of the directory at the given path.
// Entries are named relative to the input directory ("./", "./sub/", "./sub/file"), symlinks to files are dereferenced,
// symlinks to directories and special files are skipped, ownership is not stored.
func TARCreate(inputDirectory string, outputFile string, opts ...CreateOption) (err error) {
	options := newCreateOptions(opts)
	newTarFile, err := os.Create(outputFile)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := newTarFile.Close(); err == nil {
			err = closeErr
		}
	}()

	tarWriter := tar.NewWriter(newTarFile)
	err = walkArchiveEntries(inputDirectory, func(relPath string, filePath string, info fs.FileInfo) error {
		return writeTarEntry(tarWriter, relPath, filePath, info, options)
	})
	// Close writes the archive footer, so its error must not be ignored
	return errors.Join(err, tarWriter.Close())
}

func writeTarEntry(tarWriter *tar.Writer, relPath string, filePath string, info fs.FileInfo, options createOptions) error {
	header, err := tar.FileInfoHeader(info, "")
	if err != nil {
		return err
	}
	header.Name = "./" + relPath
	if info.IsDir() {
		header.Name = "./"
		if relPath != "." {
			header.Name += relPath + "/"
		}
	}
	header.Uid, header.Gid, header.Uname, header.Gname = 0, 0, "", ""
	if options.stripTimestamps {
		header.ModTime = tarFixedModTime
	}

	if err := tarWriter.WriteHeader(header); err != nil {
		return err
	}
	if info.IsDir() {
		return nil
	}

	file, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer file.Close()

	_, err = io.Copy(tarWriter, file)
	return err
}

// TARExtract extracts a tar archive at the given path into the given directory.
// Only directories and regular files are extracted, other entry types are skipped. Entries escaping the output directory are rejected.
func TARExtract(archiveFile string, outputDirectory string) error {
	tarFile, err := os.Open(archiveFile)
	if err != nil {
		return err
	}
	defer tarFile.Close()

	if err := os.MkdirAll(outputDirectory, 0o755); err != nil {
		return err
	}

	tarReader := tar.NewReader(tarFile)
	for {
		header, err := tarReader.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}

		destPath, err := safeJoin(outputDirectory, header.Name)
		if err != nil {
			return err
		}

		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(destPath, 0o755); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA: //nolint:staticcheck // TypeRegA is still written by some old tools
			if err := extractFile(destPath, tarReader, fs.FileMode(header.Mode).Perm()); err != nil {
				return fmt.Errorf("failed to extract %s: %w", header.Name, err)
			}
		}
	}
}

// extractFile writes the content of reader to destPath and applies the given permissions.
func extractFile(destPath string, reader io.Reader, perm fs.FileMode) (err error) {
	if perm == 0 {
		perm = 0o644
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}

	newFile, err := os.OpenFile(destPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := newFile.Close(); err == nil {
			err = closeErr
		}
	}()

	if _, err = io.Copy(newFile, reader); err != nil {
		return err
	}
	// OpenFile doesn't change the mode of existing files and is subject to umask
	return newFile.Chmod(perm)
}
