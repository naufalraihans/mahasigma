package usecase

import (
	"context"

	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/sanitize"
)

const (
	SeedContentAuthorEmail        = "seed-author@mahasigma.invalid"
	SeedContentAuthorPasswordHash = "!seed-content-login-disabled"
	SeedContentAuthorName         = "Tim Editorial Mahasigma"

	SeedContentCategorySlug   = "persiapan-snbt"
	SeedContentCategoryName   = "Persiapan SNBT"
	SeedContentSubtestSlug    = "penalaran-umum"
	SeedContentSubtestName    = "Penalaran Umum"
	SeedContentChapterSlug    = "pengantar-penalaran-umum"
	SeedContentChapterTitle   = "Pengantar Penalaran Umum"
	SeedContentUniversitySlug = "universitas-contoh-nusantara"
	SeedContentUniversityName = "Universitas Contoh Nusantara"
	SeedContentMajorS1Name    = "Ilmu Komputer"
	SeedContentMajorD3Name    = "Administrasi Perkantoran"
	SeedContentBlogSlug       = "strategi-belajar-snbt"
	SeedContentBlogTitle      = "Strategi Belajar SNBT yang Konsisten"
	SeedContentReviewAuthor   = "Rina Kusuma"
	SeedContentReviewSchool   = "SMA Negeri 1 Contoh"
	SeedContentPackageSlug    = "paket-intensif-snbt"
	SeedContentPackageName    = "Paket Intensif SNBT"

	SeedContentPackagePrice         = 99000
	SeedContentPackageOriginalPrice = 149000
	SeedContentPackageDurationDays  = 30
)

type SeedContentRepository interface {
	SeedContent(context.Context, entity.SeedContentPlan) (entity.SeedContentResult, error)
}

type SeedContent struct {
	repository SeedContentRepository
}

func NewSeedContent(repository SeedContentRepository) *SeedContent {
	return &SeedContent{repository: repository}
}

func (s *SeedContent) Seed(ctx context.Context) (entity.SeedContentResult, error) {
	return s.repository.SeedContent(ctx, seedContentPlan())
}

func seedContentPlan() entity.SeedContentPlan {
	const (
		chapterHTML = `<h2>Pengantar Penalaran Umum</h2><p>Penalaran umum menguji kemampuan memahami, menganalisis, dan mengevaluasi informasi.</p><ul><li>Baca stimulus dengan cermat.</li><li>Pilih kesimpulan yang paling didukung informasi.</li></ul><p>Gunakan materi ini sebagai titik awal sebelum berlatih soal.</p>`
		blogHTML    = `<h2>Mulai dari target kecil</h2><p>Belajar SNBT lebih efektif bila dilakukan rutin dengan target yang terukur.</p><ul><li>Bagi materi ke dalam sesi singkat.</li><li>Evaluasi hasil latihan setiap akhir pekan.</li></ul><p>Konsistensi lebih penting daripada durasi belajar yang panjang dalam satu hari.</p>`
	)

	return entity.SeedContentPlan{
		Author: entity.SeedContentAuthor{
			Email:        SeedContentAuthorEmail,
			PasswordHash: SeedContentAuthorPasswordHash,
			Name:         SeedContentAuthorName,
		},
		LessonCategory: entity.SeedContentLessonCategory{
			Slug:        SeedContentCategorySlug,
			Name:        SeedContentCategoryName,
			Description: "Materi dasar dan strategi belajar untuk persiapan SNBT.",
			OrderIndex:  10,
		},
		LessonSubtest: entity.SeedContentLessonSubtest{
			Slug:        SeedContentSubtestSlug,
			Name:        SeedContentSubtestName,
			Description: "Latihan memahami, menganalisis, dan mengevaluasi informasi.",
			OrderIndex:  1,
		},
		LessonChapter: entity.SeedContentLessonChapter{
			Slug:        SeedContentChapterSlug,
			Title:       SeedContentChapterTitle,
			Content:     sanitize.ChapterHTML(chapterHTML),
			OrderIndex:  1,
			IsPublished: true,
		},
		University: entity.SeedContentUniversity{
			Slug:        SeedContentUniversitySlug,
			Name:        SeedContentUniversityName,
			ShortName:   "UCN",
			City:        "Jakarta",
			Province:    "DKI Jakarta",
			WebsiteURL:  "https://example.test/ucn",
			Description: "Kampus contoh untuk mencoba fitur katalog Mahasigma.",
		},
		Majors: []entity.SeedContentMajor{
			{
				Name:        SeedContentMajorS1Name,
				Degree:      "S1",
				Description: "Program sarjana bidang ilmu komputer.",
			},
			{
				Name:        SeedContentMajorD3Name,
				Degree:      "D3",
				Description: "Program diploma tiga bidang administrasi perkantoran.",
			},
		},
		BlogPost: entity.SeedContentBlogPost{
			Slug:    SeedContentBlogSlug,
			Title:   SeedContentBlogTitle,
			Excerpt: "Langkah sederhana untuk menyusun jadwal belajar SNBT yang realistis.",
			Content: sanitize.ChapterHTML(blogHTML),
			Status:  "published",
		},
		Review: entity.SeedContentReview{
			AuthorName:   SeedContentReviewAuthor,
			AuthorSchool: SeedContentReviewSchool,
			Rating:       5,
			Content:      "Materi lessons dan tryoutnya mudah diikuti. Saya jadi lebih percaya diri mengerjakan soal SNBT.",
			IsPublished:  true,
		},
		Package: entity.SeedContentPackage{
			Slug:          SeedContentPackageSlug,
			Name:          SeedContentPackageName,
			Description:   "Akses paket latihan intensif SNBT selama 30 hari.",
			Price:         SeedContentPackagePrice,
			OriginalPrice: SeedContentPackageOriginalPrice,
			DurationDays:  SeedContentPackageDurationDays,
			Status:        "active",
		},
	}
}

var _ SeedContentRepository = (*repository.ContentSeed)(nil)
