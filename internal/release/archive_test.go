package release

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func releaseRepoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("repo root: %v", err)
	}
	return root
}

func TestArchiveMembersContainLicenseAndNotices(t *testing.T) {
	root := releaseRepoRoot(t)
	opt := Options{Root: root}
	members := archiveMembers(opt, Target{GOOS: "linux", GOARCH: "amd64"}, filepath.Join(root, "staging"))
	var names []string
	for _, m := range members {
		names = append(names, m.Name)
		if m.Name == "lspdev" {
			if m.Mode != 0o755 {
				t.Errorf("binary mode %o, want 755", m.Mode)
			}
			continue
		}
		if m.Mode != 0o644 {
			t.Errorf("%s mode %o, want 644", m.Name, m.Mode)
		}
		if _, err := os.Stat(m.Source); err != nil {
			t.Errorf("member %s source %s: %v", m.Name, m.Source, err)
		}
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"LICENSE", "THIRD_PARTY_NOTICES.md", "lspdev"}) {
		t.Fatalf("members %v", names)
	}
	if got := archiveMembers(opt, Target{GOOS: "windows", GOARCH: "arm64"}, "staging"); !slices.ContainsFunc(got, func(m archiveMember) bool { return m.Name == "lspdev.exe" }) {
		t.Fatalf("windows members lack lspdev.exe: %+v", got)
	}
}

func TestArchivesAreReproducibleAndCarryNotices(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "binary")
	text := filepath.Join(dir, "license")
	notices := filepath.Join(dir, "notices")
	if err := os.WriteFile(bin, []byte("binary bytes\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(text, []byte("license text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(notices, []byte("notices text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	members := []archiveMember{
		{Name: "lspdev", Source: bin, Mode: 0o755},
		{Name: "LICENSE", Source: text, Mode: 0o644},
		{Name: "THIRD_PARTY_NOTICES.md", Source: notices, Mode: 0o644},
	}
	modTime := time.Unix(1700000000, 0).UTC()
	tarOne := filepath.Join(dir, "one.tar.gz")
	tarTwo := filepath.Join(dir, "two.tar.gz")
	for _, path := range []string{tarOne, tarTwo} {
		if err := writeArchive(path, "linux", append([]archiveMember(nil), members...), modTime); err != nil {
			t.Fatalf("write tar: %v", err)
		}
	}
	a, err := os.ReadFile(tarOne)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(tarTwo)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("two tar.gz runs differ")
	}
	checkTarArchive(t, tarOne, modTime)

	zipOne := filepath.Join(dir, "one.zip")
	zipTwo := filepath.Join(dir, "two.zip")
	for _, path := range []string{zipOne, zipTwo} {
		if werr := writeArchive(path, "windows", append([]archiveMember(nil), members...), modTime); werr != nil {
			t.Fatalf("write zip: %v", werr)
		}
	}
	c, err := os.ReadFile(zipOne)
	if err != nil {
		t.Fatal(err)
	}
	d, err := os.ReadFile(zipTwo)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(c, d) {
		t.Fatal("two zip runs differ")
	}
	checkZipArchive(t, zipOne)
}

func checkTarArchive(t *testing.T, path string, modTime time.Time) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	gr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = gr.Close() }()
	tr := tar.NewReader(gr)
	var names []string
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, hdr.Name)
		wantMode := int64(0o644)
		if hdr.Name == "lspdev" {
			wantMode = 0o755
		}
		if hdr.Mode != wantMode {
			t.Errorf("%s mode %o, want %o", hdr.Name, hdr.Mode, wantMode)
		}
		if hdr.Uid != 0 || hdr.Gid != 0 || hdr.Uname != "" || hdr.Gname != "" {
			t.Errorf("tar header %s has owner metadata: %+v", hdr.Name, hdr)
		}
		if !hdr.ModTime.Equal(modTime) {
			t.Errorf("%s mtime %v, want %v", hdr.Name, hdr.ModTime, modTime)
		}
	}
	if !slices.Equal(names, []string{"LICENSE", "THIRD_PARTY_NOTICES.md", "lspdev"}) {
		t.Fatalf("tar members = %v", names)
	}
}

func checkZipArchive(t *testing.T, path string) {
	t.Helper()
	r, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	var names []string
	for _, f := range r.File {
		names = append(names, f.Name)
		wantMode := os.FileMode(0o644)
		if f.Name == "lspdev" {
			wantMode = 0o755
		}
		if f.Mode().Perm() != wantMode {
			t.Errorf("%s mode %o, want %o", f.Name, f.Mode().Perm(), wantMode)
		}
		if strings.Contains(f.Name, "/") {
			t.Errorf("%s is not at the archive root", f.Name)
		}
	}
	if !slices.Equal(names, []string{"LICENSE", "THIRD_PARTY_NOTICES.md", "lspdev"}) {
		t.Fatalf("zip members = %v", names)
	}
}

func TestValidateInputsRequiresLicenseAndNotices(t *testing.T) {
	dir := t.TempDir()
	if err := validateInputs(dir); err == nil {
		t.Fatal("validateInputs accepted a directory without LICENSE")
	}
	if err := os.WriteFile(filepath.Join(dir, "LICENSE"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateInputs(dir); err == nil {
		t.Fatal("validateInputs accepted a directory without THIRD_PARTY_NOTICES.md")
	}
	if err := os.WriteFile(filepath.Join(dir, "THIRD_PARTY_NOTICES.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateInputs(dir); err != nil {
		t.Fatalf("validateInputs: %v", err)
	}
}
