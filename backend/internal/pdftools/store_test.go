package pdftools

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestNewStoreRejectsEmptyDirectory(t *testing.T) {
	if _, err := NewStore("   "); err == nil {
		t.Fatal("NewStore() accepted an empty data directory")
	}
}

func TestStorePrivateLayoutAndPermissions(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	if err := store.EnsureJobDir(42); err != nil {
		t.Fatalf("EnsureJobDir() error = %v", err)
	}
	jobDir := store.JobDir(42)
	if want := filepath.Join(store.Directory(), "jobs", "42"); jobDir != want {
		t.Fatalf("JobDir(42) = %q, want %q", jobDir, want)
	}
	content := []byte("%PDF-1.7\ncontoh")
	if err := store.WriteSource(42, content); err != nil {
		t.Fatalf("WriteSource() error = %v", err)
	}
	got, err := os.ReadFile(store.SourcePath(42))
	if err != nil || string(got) != string(content) {
		t.Fatalf("source.pdf = %q, %v", got, err)
	}
	if runtime.GOOS != "windows" {
		assertMode(t, jobDir, 0o700)
		assertMode(t, store.SourcePath(42), 0o600)
	}
	if err := store.WriteSource(42, content); err == nil {
		t.Fatal("WriteSource() overwrote an existing source.pdf")
	}

	for _, invalid := range []int64{0, -1} {
		if err := store.EnsureJobDir(invalid); !errors.Is(err, ErrInvalidJobID) {
			t.Errorf("EnsureJobDir(%d) error = %v, want ErrInvalidJobID", invalid, err)
		}
		if err := store.WriteSource(invalid, content); !errors.Is(err, ErrInvalidJobID) {
			t.Errorf("WriteSource(%d) error = %v, want ErrInvalidJobID", invalid, err)
		}
		if err := store.RemoveJobDir(invalid); !errors.Is(err, ErrInvalidJobID) {
			t.Errorf("RemoveJobDir(%d) error = %v, want ErrInvalidJobID", invalid, err)
		}
	}
}

func assertMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	if runtime.GOOS == "windows" {
		// Windows does not model POSIX permission bits; the modes are verified
		// on Linux via the cross-compiled build and production hosts.
		return
	}
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Errorf("%s mode = %o, want %o", path, got, want)
	}
}

func TestStorePrepareRunAndCleanup(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.PrepareRun(7); !errors.Is(err, ErrSourceMissing) {
		t.Fatalf("PrepareRun() without job dir error = %v, want ErrSourceMissing", err)
	}
	if err := store.EnsureJobDir(7); err != nil {
		t.Fatal(err)
	}
	if err := store.PrepareRun(7); !errors.Is(err, ErrSourceMissing) {
		t.Fatalf("PrepareRun() without source error = %v, want ErrSourceMissing", err)
	}
	if err := store.WriteSource(7, []byte("%PDF-1.4")); err != nil {
		t.Fatal(err)
	}
	// Stale leftovers from a previous crashed run must be cleared, and the
	// bundle directory must not exist when the tool starts (the tool requires
	// a new output directory).
	if err := os.MkdirAll(filepath.Join(store.BundleDir(7), "assets"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store.BundleDir(7), "staging.md"), []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.ProgressPath(7), []byte(`{"stage":"old"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(store.TmpDir(7), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := store.PrepareRun(7); err != nil {
		t.Fatalf("PrepareRun() error = %v", err)
	}
	if _, err := os.Lstat(store.BundleDir(7)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("stale bundle still exists after PrepareRun: %v", err)
	}
	if _, err := os.Lstat(store.ProgressPath(7)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("stale progress.json still exists after PrepareRun: %v", err)
	}
	assertMode(t, store.TmpDir(7), 0o700)

	// Simulate tool output, then verify cleanup keeps bundle assets on success
	// and removes everything on failure.
	if err := os.MkdirAll(store.AssetsDir(7), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store.AssetsDir(7), "figure-p0001-q0001-0001.png"), []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.ProgressPath(7), []byte(`{"stage":"done"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.CleanupRunArtifacts(7); err != nil {
		t.Fatalf("CleanupRunArtifacts() error = %v", err)
	}
	for _, removed := range []string{store.SourcePath(7), store.ProgressPath(7), store.TmpDir(7)} {
		if _, err := os.Lstat(removed); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s still exists after CleanupRunArtifacts: %v", removed, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(store.AssetsDir(7), "figure-p0001-q0001-0001.png")); err != nil {
		t.Fatalf("bundle asset removed by CleanupRunArtifacts: %v", err)
	}

	if err := store.CleanupFailedRun(7); err != nil {
		t.Fatalf("CleanupFailedRun() error = %v", err)
	}
	if _, err := os.Lstat(store.BundleDir(7)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("bundle still exists after CleanupFailedRun: %v", err)
	}
	if err := store.RemoveJobDir(7); err != nil {
		t.Fatalf("RemoveJobDir() error = %v", err)
	}
	if _, err := os.Lstat(store.JobDir(7)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("job dir still exists after RemoveJobDir: %v", err)
	}
	// Removing a missing job dir is idempotent.
	if err := store.RemoveJobDir(7); err != nil {
		t.Errorf("RemoveJobDir() on missing dir error = %v", err)
	}
}

func TestValidAssetName(t *testing.T) {
	valid := []string{"page-0001.png", "figure-p0001-q0001-0001.png", "Figure_1.JPG", "a.webp", "x.jpeg"}
	for _, name := range valid {
		if !ValidAssetName(name) {
			t.Errorf("ValidAssetName(%q) = false, want true", name)
		}
	}
	invalid := []string{
		"", ".", "..", "../secret.png", "assets/page-0001.png", `assets\page-0001.png`,
		".hidden.png", "a..b.png", "page 1.png", "page-1.svg", "page-1.pdf", "page-1.html",
		"page-1.png\x00", "page-1.png\n", strings.Repeat("a", 130) + ".png", "-dash.png", "_under.png",
	}
	for _, name := range invalid {
		if ValidAssetName(name) {
			t.Errorf("ValidAssetName(%q) = true, want false", name)
		}
	}
}

func TestStoreAssetsListOpenAndSymlinkSafety(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.EnsureJobDir(3); err != nil {
		t.Fatal(err)
	}
	assets, err := store.ListAssets(3)
	if err != nil || len(assets) != 0 {
		t.Fatalf("ListAssets() without bundle = %v, %v", assets, err)
	}
	assetsDir := store.AssetsDir(3)
	if err := os.MkdirAll(assetsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"page-0001.png":               "preview-bytes",
		"figure-p0001-q0001-0001.png": "figure-bytes",
		"notes.txt":                   "ignored",
		"other.png":                   "other-bytes",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(assetsDir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(assetsDir, "sub.png"), 0o700); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside.png")
	if err := os.WriteFile(outside, []byte("outside-secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	canSymlink := os.Symlink(outside, filepath.Join(assetsDir, "link.png")) == nil

	assets, err = store.ListAssets(3)
	if err != nil {
		t.Fatalf("ListAssets() error = %v", err)
	}
	if len(assets) != 3 {
		t.Fatalf("ListAssets() = %+v, want 3 image assets", assets)
	}
	// Sorted by name: figure-..., other.png, page-0001.png
	if assets[0].Name != "figure-p0001-q0001-0001.png" || assets[0].Kind != "figure" || assets[0].Mime != "image/png" || assets[0].Bytes != int64(len("figure-bytes")) {
		t.Errorf("assets[0] = %+v", assets[0])
	}
	if assets[1].Name != "other.png" || assets[1].Kind != "other" || assets[1].Mime != "image/png" {
		t.Errorf("assets[1] = %+v", assets[1])
	}
	if assets[2].Name != "page-0001.png" || assets[2].Kind != "preview" {
		t.Errorf("assets[2] = %+v", assets[2])
	}

	file, asset, err := store.OpenAsset(3, "figure-p0001-q0001-0001.png")
	if err != nil {
		t.Fatalf("OpenAsset() error = %v", err)
	}
	_ = file.Close()
	if asset.Kind != "figure" || asset.Mime != "image/png" {
		t.Errorf("OpenAsset() asset = %+v", asset)
	}
	for _, name := range []string{"missing.png", "../outside.png", "notes.txt", "sub.png"} {
		if _, _, err := store.OpenAsset(3, name); !errors.Is(err, ErrAssetNotFound) {
			t.Errorf("OpenAsset(%q) error = %v, want ErrAssetNotFound", name, err)
		}
	}
	if canSymlink {
		if _, _, err := store.OpenAsset(3, "link.png"); !errors.Is(err, ErrAssetNotFound) {
			t.Errorf("OpenAsset(link.png) followed a symlink: %v", err)
		}
	}
}

func TestStoreRejectsSymlinkedJobDirectory(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, store.JobDir(9)); err != nil {
		t.Skipf("symlinks unavailable on this platform: %v", err)
	}
	if err := store.EnsureJobDir(9); err == nil {
		t.Fatal("EnsureJobDir() accepted a symlinked job directory")
	}
}

func TestSanitizeFilename(t *testing.T) {
	cases := map[string]string{
		"soal.pdf":                          "soal.pdf",
		"../../etc/passwd":                  "passwd",
		`C:\Users\admin\Downloads\soal.pdf`: "soal.pdf",
		"  laporan\tsemester\n.pdf ":        "laporansemester.pdf",
		"..":                                "dokumen.pdf",
		"":                                  "dokumen.pdf",
		".hidden.pdf":                       "hidden.pdf",
		"a/b/":                              "dokumen.pdf",
	}
	for input, want := range cases {
		if got := SanitizeFilename(input); got != want {
			t.Errorf("SanitizeFilename(%q) = %q, want %q", input, got, want)
		}
	}
	long := SanitizeFilename(strings.Repeat("x", 400) + ".pdf")
	if len([]rune(long)) != 200 {
		t.Errorf("SanitizeFilename() long name runes = %d, want 200", len([]rune(long)))
	}
}
