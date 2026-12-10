package compress

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"
)

// createTestTree creates nested dirs, an empty dir, an executable and (if supported) a file symlink.
func createTestTree(t *testing.T) (dir string, hasSymlink bool) {
	dir = t.TempDir()
	must(t, os.MkdirAll(filepath.Join(dir, "sub", "nested"), 0o755))
	must(t, os.MkdirAll(filepath.Join(dir, "empty"), 0o755))
	must(t, os.WriteFile(filepath.Join(dir, "root.txt"), []byte("root"), 0o644))
	must(t, os.WriteFile(filepath.Join(dir, "sub", "nested", "deep.txt"), []byte("deep"), 0o644))
	must(t, os.WriteFile(filepath.Join(dir, "run.sh"), []byte("#!/bin/sh"), 0o755))
	hasSymlink = os.Symlink("root.txt", filepath.Join(dir, "link.txt")) == nil
	return dir, hasSymlink
}

func assertExtractedTree(t *testing.T, outDir string, hasSymlink bool) {
	assertFile(t, filepath.Join(outDir, "root.txt"), "root")
	assertFile(t, filepath.Join(outDir, "sub", "nested", "deep.txt"), "deep")
	if info, err := os.Stat(filepath.Join(outDir, "empty")); err != nil || !info.IsDir() {
		t.Errorf("empty dir missing")
	}
	if hasSymlink {
		assertFile(t, filepath.Join(outDir, "link.txt"), "root")
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Join(outDir, "run.sh"))
		must(t, err)
		if info.Mode().Perm() != 0o755 {
			t.Errorf("run.sh mode = %v", info.Mode().Perm())
		}
	}
}

func assertFile(t *testing.T, path string, content string) {
	data, err := os.ReadFile(path)
	must(t, err)
	if string(data) != content {
		t.Errorf("%s: got %q, want %q", path, data, content)
	}
}

func TestTARRoundTrip(t *testing.T) {
	inputDir, hasSymlink := createTestTree(t)
	archive := filepath.Join(t.TempDir(), "test.tar")

	// trailing slash and non-clean input paths must not break entry names
	for _, input := range []string{inputDir, inputDir + string(filepath.Separator), filepath.Join(inputDir, "sub") + "/../"} {
		must(t, TARCreate(input, archive))

		names := tarEntryNames(t, archive)
		for _, want := range []string{"./", "./empty/", "./sub/nested/", "./sub/nested/deep.txt"} {
			if !slices.Contains(names, want) {
				t.Errorf("%s: missing entry %s in %v", input, want, names)
			}
		}

		outDir := t.TempDir()
		must(t, TARExtract(archive, outDir))
		assertExtractedTree(t, outDir, hasSymlink)
	}
}

func tarEntryNames(t *testing.T, archive string) []string {
	f, err := os.Open(archive)
	must(t, err)
	defer f.Close()

	var names []string
	r := tar.NewReader(f)
	for {
		h, err := r.Next()
		if err != nil {
			break
		}
		if h.ModTime.IsZero() {
			t.Errorf("missing mtime for %s", h.Name)
		}
		names = append(names, h.Name)
	}
	return names
}

func TestTARExtractRejectsTraversal(t *testing.T) {
	for _, name := range []string{"../evil.txt", "./a/../../evil.txt", "/abs/evil.txt"} {
		archive := filepath.Join(t.TempDir(), "evil.tar")
		f, err := os.Create(archive)
		must(t, err)
		w := tar.NewWriter(f)
		must(t, w.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: 4, Typeflag: tar.TypeReg}))
		_, err = w.Write([]byte("evil"))
		must(t, err)
		must(t, w.Close())
		must(t, f.Close())

		outDir := filepath.Join(t.TempDir(), "out")
		if TARExtract(archive, outDir) == nil {
			t.Errorf("%s: expected error", name)
		}
		assertNotExists(t, filepath.Join(filepath.Dir(outDir), "evil.txt"))
	}
}

func TestTARExtractSkipsSymlinks(t *testing.T) {
	archive := filepath.Join(t.TempDir(), "link.tar")
	f, err := os.Create(archive)
	must(t, err)
	w := tar.NewWriter(f)
	must(t, w.WriteHeader(&tar.Header{Name: "./link", Linkname: "/etc/passwd", Typeflag: tar.TypeSymlink}))
	must(t, w.Close())
	must(t, f.Close())

	outDir := t.TempDir()
	must(t, TARExtract(archive, outDir))
	assertNotExists(t, filepath.Join(outDir, "link"))
}

func TestZIPRoundTrip(t *testing.T) {
	inputDir, hasSymlink := createTestTree(t)
	archive := filepath.Join(t.TempDir(), "test.zip")

	for _, input := range []string{inputDir, inputDir + string(filepath.Separator)} {
		must(t, ZIPCreate(input, archive))

		outDir := t.TempDir()
		must(t, ZIPExtract(archive, outDir))
		assertExtractedTree(t, outDir, hasSymlink)
	}
}

func TestZIPExtractRejectsTraversal(t *testing.T) {
	archive := filepath.Join(t.TempDir(), "evil.zip")
	f, err := os.Create(archive)
	must(t, err)
	w := zip.NewWriter(f)
	fw, err := w.Create("../evil.txt")
	must(t, err)
	_, err = fw.Write([]byte("evil"))
	must(t, err)
	must(t, w.Close())
	must(t, f.Close())

	outDir := filepath.Join(t.TempDir(), "out")
	if ZIPExtract(archive, outDir) == nil {
		t.Error("expected error")
	}
	assertNotExists(t, filepath.Join(filepath.Dir(outDir), "evil.txt"))
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func assertNotExists(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("%s should not exist", path)
	}
}

func TestCreateWithoutTimestampsIsReproducible(t *testing.T) {
	inputDir, _ := createTestTree(t)
	outDir := t.TempDir()

	for name, create := range map[string]func(string, string, ...CreateOption) error{"tar": TARCreate, "zip": ZIPCreate} {
		first := filepath.Join(outDir, "first."+name)
		second := filepath.Join(outDir, "second."+name)
		must(t, create(inputDir, first, WithoutTimestamps()))
		must(t, os.Chtimes(filepath.Join(inputDir, "root.txt"), time.Now(), time.Now().Add(time.Hour)))
		must(t, create(inputDir, second, WithoutTimestamps()))

		a, err := os.ReadFile(first)
		must(t, err)
		b, err := os.ReadFile(second)
		must(t, err)
		if !bytes.Equal(a, b) {
			t.Errorf("%s: archives differ", name)
		}
	}
}
