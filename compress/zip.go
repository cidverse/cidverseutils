package compress

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
)

// ZIPCreate creates a zip archive of the directory at the given path.
// Symlinks to files are dereferenced, symlinks to directories and special files are skipped.
func ZIPCreate(inputDirectory string, outputFile string, opts ...CreateOption) (err error) {
	options := newCreateOptions(opts)
	newZipFile, err := os.Create(outputFile)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := newZipFile.Close(); err == nil {
			err = closeErr
		}
	}()

	zipWriter := zip.NewWriter(newZipFile)
	err = walkArchiveEntries(inputDirectory, func(relPath string, filePath string, info fs.FileInfo) error {
		if relPath == "." {
			return nil // zip has no root entry
		}
		return writeZipEntry(zipWriter, relPath, filePath, info, options)
	})
	// Close writes the central directory, so its error must not be ignored
	return errors.Join(err, zipWriter.Close())
}

func writeZipEntry(zipWriter *zip.Writer, relPath string, filePath string, info fs.FileInfo, options createOptions) error {
	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	header.Name = relPath
	if info.IsDir() {
		header.Name += "/"
	}
	if options.stripTimestamps {
		header.Modified = zipFixedModTime
	}

	writer, err := zipWriter.CreateHeader(header)
	if err != nil {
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

	_, err = io.Copy(writer, file)
	return err
}

// ZIPExtract unzips the zip archive at the given path into the given directory.
// Only directories and regular files are extracted, other entry types are skipped. Entries escaping the output directory are rejected.
func ZIPExtract(archiveFile string, outputDirectory string) error {
	zipReader, err := zip.OpenReader(archiveFile)
	if err != nil {
		return err
	}
	defer zipReader.Close()

	if err = os.MkdirAll(outputDirectory, 0o755); err != nil {
		return err
	}

	for _, file := range zipReader.File {
		destPath, err := safeJoin(outputDirectory, file.Name)
		if err != nil {
			return err
		}

		mode := file.Mode()
		switch {
		case mode.IsDir():
			if err = os.MkdirAll(destPath, 0o755); err != nil {
				return err
			}
		case mode.IsRegular():
			if err = extractZipFile(file, destPath); err != nil {
				return fmt.Errorf("failed to extract %s: %w", file.Name, err)
			}
		}
	}

	return nil
}

func extractZipFile(file *zip.File, destPath string) error {
	fileReader, err := file.Open()
	if err != nil {
		return err
	}
	defer fileReader.Close()

	return extractFile(destPath, fileReader, file.Mode().Perm())
}
