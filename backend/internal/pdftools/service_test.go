package pdftools

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/pdfjobs"
)

func TestServiceCreateJobStoresPrivateSourceAndNotifies(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := newMemRepo()
	service := NewService(repo, store)
	notifications := 0
	service.SetNotifier(func() { notifications++ })

	content := []byte("%PDF-1.7\nsource-bytes")
	job, err := service.CreateJob(context.Background(), 17, `C:\Users\admin\rahasia/soal ujian.pdf`, content)
	if err != nil {
		t.Fatalf("CreateJob() error = %v", err)
	}
	if job.Status != "queued" || job.OriginalFilename != "soal ujian.pdf" {
		t.Fatalf("created job = %+v", job)
	}
	if job.CreatedBy == nil || *job.CreatedBy != 17 {
		t.Fatalf("created_by = %v, want 17", job.CreatedBy)
	}
	if job.ProgressStage == nil || *job.ProgressStage != "queued" || job.ProgressCurrent == nil || *job.ProgressCurrent != 0 || job.ProgressTotal == nil || *job.ProgressTotal != 0 {
		t.Fatalf("initial progress = %+v", job)
	}
	if notifications != 1 {
		t.Errorf("notifier calls = %d, want 1", notifications)
	}
	source, err := os.ReadFile(store.SourcePath(job.ID))
	if err != nil || !bytes.Equal(source, content) {
		t.Fatalf("source.pdf = %q, %v", source, err)
	}
	info, err := os.Lstat(store.JobDir(job.ID))
	if err != nil || !info.IsDir() {
		t.Fatalf("job dir missing: %v", err)
	}
	// Path components never derive from the uploaded filename.
	entries, err := os.ReadDir(filepath.Join(store.Directory(), "jobs"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("jobs dir entries = %v, %v", entries, err)
	}
}

func TestServiceCreateJobRejectsInvalidPDF(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := newMemRepo()
	service := NewService(repo, store)
	oversized := append([]byte("%PDF-"), bytes.Repeat([]byte("a"), MaxPDFBytes)...)
	cases := map[string][]byte{
		"empty":     nil,
		"not pdf":   []byte("<html>not a pdf</html>"),
		"pdf later": []byte("x%PDF-1.7"),
		"oversized": oversized,
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := service.CreateJob(context.Background(), 1, "soal.pdf", content); !errors.Is(err, ErrInvalidPDF) {
				t.Fatalf("CreateJob() error = %v, want ErrInvalidPDF", err)
			}
		})
	}
	if _, total, _ := repo.List(context.Background(), 10, 0); total != 0 {
		t.Errorf("invalid uploads created %d rows", total)
	}
	entries, _ := os.ReadDir(filepath.Join(store.Directory(), "jobs"))
	if len(entries) != 0 {
		t.Errorf("invalid uploads created job directories: %v", entries)
	}
}

func TestServiceCreateJobRemovesDirectoryWhenInsertCommitFails(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := newMemRepo()
	repo.createCommitErr = errors.New("commit failed")
	service := NewService(repo, store)
	notified := false
	service.SetNotifier(func() { notified = true })

	if _, err := service.CreateJob(context.Background(), 1, "soal.pdf", []byte("%PDF-1.7\n")); err == nil {
		t.Fatal("CreateJob() succeeded despite commit failure")
	}
	if notified {
		t.Error("notifier must not fire when creation fails")
	}
	entries, err := os.ReadDir(filepath.Join(store.Directory(), "jobs"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("job directory left behind after commit failure: %v", entries)
	}
}

func TestServiceUpdateMarkdownTransitionsAndLimits(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := newMemRepo()
	service := NewService(repo, store)
	now := time.Now()
	base := entity.PDFJob{ID: 1, CreatedBy: nil, OriginalFilename: "soal.pdf", CreatedAt: now, UpdatedAt: now}
	succeeded := base
	succeeded.ID = 10
	succeeded.Status = entity.PDFJobStatusSucceeded
	succeeded.Markdown = stringPointer("awal")
	succeeded.ResultSummary = []byte(`{"mode":"vision-llm"}`)
	repo.seedJob(succeeded)
	queued := base
	queued.ID = 11
	queued.Status = entity.PDFJobStatusQueued
	repo.seedJob(queued)
	failed := base
	failed.ID = 12
	failed.Status = entity.PDFJobStatusFailed
	repo.seedJob(failed)

	ctx := context.Background()
	updated, err := service.UpdateMarkdown(ctx, 10, "markdown baru ✓")
	if err != nil {
		t.Fatalf("UpdateMarkdown() error = %v", err)
	}
	if updated.Job.Markdown == nil || *updated.Job.Markdown != "markdown baru ✓" || updated.Job.Status != "succeeded" {
		t.Fatalf("updated job = %+v", updated.Job)
	}
	if updated.Assets == nil || len(updated.Assets) != 0 {
		t.Errorf("assets = %#v, want empty non-nil slice", updated.Assets)
	}
	if len(updated.Job.ResultSummary) == 0 {
		t.Error("result_summary must be preserved on markdown edit")
	}

	// Empty string is a valid markdown value.
	if got, err := service.UpdateMarkdown(ctx, 10, ""); err != nil || got.Job.Markdown == nil || *got.Job.Markdown != "" {
		t.Fatalf("UpdateMarkdown(empty) = %+v, %v", got.Job.Markdown, err)
	}

	for _, id := range []int64{11, 12} {
		if _, err := service.UpdateMarkdown(ctx, id, "x"); !errors.Is(err, ErrJobNotEditable) {
			t.Errorf("UpdateMarkdown(%d) error = %v, want ErrJobNotEditable", id, err)
		}
	}
	if _, err := service.UpdateMarkdown(ctx, 999, "x"); !errors.Is(err, ErrJobNotFound) {
		t.Errorf("UpdateMarkdown(missing) error = %v, want ErrJobNotFound", err)
	}
	exact := strings.Repeat("a", MaxMarkdownBytes)
	if got, err := service.UpdateMarkdown(ctx, 10, exact); err != nil {
		t.Errorf("UpdateMarkdown(exactly 1,000,000 bytes) error = %v", err)
	} else if got.Job.Markdown == nil || len(*got.Job.Markdown) != MaxMarkdownBytes {
		t.Error("exact-limit markdown was not stored")
	}
	if _, err := service.UpdateMarkdown(ctx, 10, exact+"a"); !errors.Is(err, ErrMarkdownTooLarge) {
		t.Errorf("UpdateMarkdown(1,000,001 bytes) error = %v, want ErrMarkdownTooLarge", err)
	}
	// UTF-8 byte length, not rune count: 500,001 two-byte runes exceed the limit.
	if _, err := service.UpdateMarkdown(ctx, 10, strings.Repeat("é", 500_001)); !errors.Is(err, ErrMarkdownTooLarge) {
		t.Errorf("UpdateMarkdown(multibyte over limit) error = %v, want ErrMarkdownTooLarge", err)
	}
	if _, err := service.UpdateMarkdown(ctx, 10, "nul\x00byte"); !errors.Is(err, ErrMarkdownInvalid) {
		t.Errorf("UpdateMarkdown(NUL) error = %v, want ErrMarkdownInvalid", err)
	}
	// Rejected updates must not modify the stored markdown.
	stored, _ := repo.Get(ctx, 10)
	if stored.Markdown == nil || *stored.Markdown != exact {
		t.Error("rejected markdown updates mutated stored markdown")
	}
}

func TestServiceDeleteJobRemovesTerminalJobsAndRejectsActiveOnes(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := newMemRepo()
	service := NewService(repo, store)
	ctx := context.Background()
	now := time.Now()

	for _, tc := range []struct {
		id     int64
		status string
	}{
		{id: 21, status: entity.PDFJobStatusQueued},
		{id: 22, status: entity.PDFJobStatusRunning},
		{id: 23, status: entity.PDFJobStatusSucceeded},
		{id: 24, status: entity.PDFJobStatusFailed},
	} {
		repo.seedJob(entity.PDFJob{ID: tc.id, OriginalFilename: "soal.pdf", Status: tc.status, CreatedAt: now, UpdatedAt: now})
		if err := store.EnsureJobDir(tc.id); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(store.JobDir(tc.id), "marker"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	for _, id := range []int64{21, 22} {
		if err := service.DeleteJob(ctx, id); !errors.Is(err, ErrJobActive) {
			t.Errorf("DeleteJob(%d) error = %v, want ErrJobActive", id, err)
		}
		if _, err := os.Stat(store.JobDir(id)); err != nil {
			t.Errorf("active job %d directory was removed: %v", id, err)
		}
		if _, err := repo.Get(ctx, id); err != nil {
			t.Errorf("active job %d row was removed: %v", id, err)
		}
	}
	for _, id := range []int64{23, 24} {
		if err := service.DeleteJob(ctx, id); err != nil {
			t.Errorf("DeleteJob(%d) error = %v", id, err)
		}
		if _, err := os.Lstat(store.JobDir(id)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("terminal job %d directory still exists: %v", id, err)
		}
		if _, err := repo.Get(ctx, id); !errors.Is(err, ErrJobNotFound) {
			t.Errorf("terminal job %d row still exists: %v", id, err)
		}
	}
	if err := service.DeleteJob(ctx, 23); !errors.Is(err, ErrJobNotFound) {
		t.Errorf("DeleteJob(already deleted) error = %v, want ErrJobNotFound", err)
	}
	if err := service.DeleteJob(ctx, 999); !errors.Is(err, ErrJobNotFound) {
		t.Errorf("DeleteJob(missing) error = %v, want ErrJobNotFound", err)
	}
}

func TestServiceGetOpenAssetAndBuildImportZip(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := newMemRepo()
	service := NewService(repo, store)
	ctx := context.Background()
	now := time.Now()
	markdown := "![Gambar](assets/figure-p0001-q0001-0001.png)\n"
	repo.seedJob(entity.PDFJob{
		ID: 31, OriginalFilename: "soal.pdf", Status: entity.PDFJobStatusSucceeded,
		Markdown: &markdown, CreatedAt: now, UpdatedAt: now,
	})
	if err := store.EnsureJobDir(31); err != nil {
		t.Fatal(err)
	}
	if err := writeBundleFiles(store.BundleDir(31), map[string]string{
		"assets/figure-p0001-q0001-0001.png": "figure-bytes",
		"assets/page-0001.png":               "preview-bytes",
		"staging.md":                         markdown,
	}); err != nil {
		t.Fatal(err)
	}

	detail, err := service.GetJob(ctx, 31)
	if err != nil {
		t.Fatalf("GetJob() error = %v", err)
	}
	if len(detail.Assets) != 2 || detail.Assets[0].Name != "figure-p0001-q0001-0001.png" || detail.Assets[0].Kind != "figure" || detail.Assets[1].Kind != "preview" {
		t.Fatalf("detail assets = %+v", detail.Assets)
	}
	if _, err := service.GetJob(ctx, 999); !errors.Is(err, ErrJobNotFound) {
		t.Errorf("GetJob(missing) error = %v, want ErrJobNotFound", err)
	}

	assetFile, err := service.OpenAsset(ctx, 31, "figure-p0001-q0001-0001.png")
	if err != nil {
		t.Fatalf("OpenAsset() error = %v", err)
	}
	_ = assetFile.File.Close()
	if assetFile.Asset.Mime != "image/png" || assetFile.Asset.Kind != "figure" {
		t.Errorf("OpenAsset() asset = %+v", assetFile.Asset)
	}
	for _, name := range []string{"../staging.md", "missing.png", "notes.txt", ".hidden.png"} {
		if _, err := service.OpenAsset(ctx, 31, name); !errors.Is(err, ErrAssetNotFound) {
			t.Errorf("OpenAsset(%q) error = %v, want ErrAssetNotFound", name, err)
		}
	}
	if _, err := service.OpenAsset(ctx, 999, "page-0001.png"); !errors.Is(err, ErrJobNotFound) {
		t.Errorf("OpenAsset(missing job) error = %v, want ErrJobNotFound", err)
	}

	archive, err := service.BuildImportZip(ctx, 31)
	if err != nil {
		t.Fatalf("BuildImportZip() error = %v", err)
	}
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	if len(reader.File) != 2 || reader.File[0].Name != "questions.md" || reader.File[1].Name != "figure/figure-p0001-q0001-0001.png" {
		names := make([]string, 0, len(reader.File))
		for _, file := range reader.File {
			names = append(names, file.Name)
		}
		t.Fatalf("ZIP entries = %v", names)
	}

	// Non-succeeded jobs have nothing to export.
	repo.seedJob(entity.PDFJob{ID: 32, OriginalFilename: "x.pdf", Status: entity.PDFJobStatusQueued, CreatedAt: now, UpdatedAt: now})
	if _, err := service.BuildImportZip(ctx, 32); !errors.Is(err, ErrJobNotReady) {
		t.Errorf("BuildImportZip(queued) error = %v, want ErrJobNotReady", err)
	}
	if _, err := service.BuildImportZip(ctx, 999); !errors.Is(err, ErrJobNotFound) {
		t.Errorf("BuildImportZip(missing) error = %v, want ErrJobNotFound", err)
	}

	// A markdown edit with a missing referenced asset makes export fail with a
	// client-facing ExportError rather than producing an incomplete package.
	if _, err := service.UpdateMarkdown(ctx, 31, "![Hilang](assets/figure-missing.png)"); err != nil {
		t.Fatal(err)
	}
	_, err = service.BuildImportZip(ctx, 31)
	var exportErr *ExportError
	if !errors.As(err, &exportErr) || exportErr.Code != "ASSET_MISSING" {
		t.Fatalf("BuildImportZip() error = %v, want ASSET_MISSING ExportError", err)
	}
}

type stubProviderResolver struct {
	provider pdfjobs.ProviderConfig
	err      error
	calls    int
}

func (r *stubProviderResolver) EffectiveProvider(context.Context) (pdfjobs.ProviderConfig, error) {
	r.calls++
	if r.err != nil {
		return pdfjobs.ProviderConfig{}, r.err
	}
	return r.provider, nil
}

func TestServiceCreateJobRequiresConfiguredProvider(t *testing.T) {
	ctx := context.Background()
	content := []byte("%PDF-1.7\nsource-bytes")

	for _, test := range []struct {
		name string
		err  error
	}{
		{name: "not configured", err: pdfjobs.ErrProviderNotConfigured},
		{name: "stored key unreadable", err: pdfjobs.ErrProviderKeyUnreadable},
		{name: "settings lookup failure", err: errors.New("settings db down")},
	} {
		t.Run(test.name, func(t *testing.T) {
			store, err := NewStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			repo := newMemRepo()
			service := NewService(repo, store)
			resolver := &stubProviderResolver{err: test.err}
			service.SetProviderResolver(resolver)
			notified := false
			service.SetNotifier(func() { notified = true })

			_, createErr := service.CreateJob(ctx, 11, "soal.pdf", content)
			if !errors.Is(createErr, test.err) {
				t.Fatalf("CreateJob() error = %v, want %v", createErr, test.err)
			}
			if resolver.calls != 1 {
				t.Errorf("provider resolver calls = %d, want 1", resolver.calls)
			}
			if notified {
				t.Error("notifier fired for blocked job")
			}
			if _, total, _ := repo.List(ctx, 10, 0); total != 0 {
				t.Errorf("blocked upload created %d job rows", total)
			}
			entries, err := os.ReadDir(filepath.Join(store.Directory(), "jobs"))
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 0 {
				t.Errorf("blocked upload created job directories: %v", entries)
			}
		})
	}

	// A complete effective provider allows enqueueing.
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := newMemRepo()
	service := NewService(repo, store)
	resolver := &stubProviderResolver{provider: pdfjobs.ProviderConfig{
		BaseURL: "https://vision.example.test/v1", ModelName: "model", APIKey: "key",
	}}
	service.SetProviderResolver(resolver)
	notifications := 0
	service.SetNotifier(func() { notifications++ })
	job, err := service.CreateJob(ctx, 11, "soal.pdf", content)
	if err != nil {
		t.Fatalf("CreateJob() with configured provider error = %v", err)
	}
	if count, total, _ := repo.List(ctx, 10, 0); total != 1 || len(count) != 1 || count[0].ID != job.ID {
		t.Fatalf("job not enqueued: total=%d", total)
	}
	if notifications != 1 || resolver.calls != 1 {
		t.Errorf("notifications=%d resolver calls=%d, want 1/1", notifications, resolver.calls)
	}
	// Invalid PDF content is still rejected before provider resolution.
	resolver.calls = 0
	if _, err := service.CreateJob(ctx, 11, "bad.pdf", []byte("not a pdf")); !errors.Is(err, ErrInvalidPDF) {
		t.Errorf("invalid PDF error = %v, want ErrInvalidPDF", err)
	}
	if resolver.calls != 0 {
		t.Errorf("provider resolver called for invalid PDF: %d", resolver.calls)
	}
}

func TestServiceListJobsPaginatesNewestFirst(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := newMemRepo()
	service := NewService(repo, store)
	base := time.Now()
	for i := 1; i <= 5; i++ {
		repo.seedJob(entity.PDFJob{
			ID: int64(i), OriginalFilename: "soal.pdf", Status: entity.PDFJobStatusQueued,
			Markdown: stringPointer("hidden-from-list"), CreatedAt: base.Add(time.Duration(i) * time.Second), UpdatedAt: base,
		})
	}
	jobs, total, err := service.ListJobs(context.Background(), 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if total != 5 || len(jobs) != 2 || jobs[0].ID != 3 || jobs[1].ID != 2 {
		t.Fatalf("page 2 = ids %v, total %d", []int64{jobs[0].ID, jobs[1].ID}, total)
	}
	if jobs[0].Markdown != nil {
		t.Error("list rows must not include markdown")
	}
	lastPage, total, err := service.ListJobs(context.Background(), 3, 2)
	if err != nil || total != 5 || len(lastPage) != 1 || lastPage[0].ID != 1 {
		t.Fatalf("last page = %+v, total %d, err %v", lastPage, total, err)
	}
}
