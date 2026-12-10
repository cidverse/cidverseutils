package compress

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// archiveEntryFunc receives the slash-separated path relative to the input directory ("." for the root).
type archiveEntryFunc func(relPath string, filePath string, info fs.FileInfo) error

// walkArchiveEntries visits directories and regular files below inputDirectory.
// Symlinks to files are dereferenced (like tar --dereference), symlinks to directories and other special files are skipped.
func walkArchiveEntries(inputDirectory string, fn archiveEntryFunc) error {
	return filepath.WalkDir(inputDirectory, func(filePath string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		rel, err := filepath.Rel(inputDirectory, filePath)
		if err != nil {
			return err
		}

		info, err := d.Info()
		if err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			if info, err = os.Stat(filePath); err != nil {
				return fmt.Errorf("failed to resolve symlink %s: %w", filePath, err)
			}
			if !info.Mode().IsRegular() {
				return nil
			}
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return nil
		}

		return fn(filepath.ToSlash(rel), filePath, info)
	})
}

// safeJoin joins an archive entry name to outputDirectory, rejecting names that would escape it.
func safeJoin(outputDirectory string, name string) (string, error) {
	local := filepath.FromSlash(name)
	if !filepath.IsLocal(local) {
		return "", fmt.Errorf("illegal file path in archive: %q", name)
	}
	return filepath.Join(outputDirectory, local), nil
}
