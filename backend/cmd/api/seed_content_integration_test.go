package main

import (
	"context"
	"os"
	"strings"
	"testing"

	"mahasigma/backend/internal/auth"
	"mahasigma/backend/internal/config"
	"mahasigma/backend/internal/database"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/timezone"
	"mahasigma/backend/internal/usecase"

	"github.com/jackc/pgx/v5/pgxpool"
)

type seedContentCounts struct {
	Author       int
	Categories   int
	Subtests     int
	Chapters     int
	Universities int
	Majors       int
	BlogPosts    int
	Reviews      int
	Packages     int
}

func TestSeedContentPostgres(t *testing.T) {
	if os.Getenv("MAHASIGMA_SEED_CONTENT_INTEGRATION") != "1" {
		t.Skip("set MAHASIGMA_SEED_CONTENT_INTEGRATION=1 to use the configured local PostgreSQL database")
	}
	timezone.UseGMT7()
	cfg, err := config.Load()
	if err != nil {
		t.Fatal("load integration configuration")
	}
	pool, err := database.NewPool(context.Background(), cfg.PoolConfig)
	if err != nil {
		t.Fatal("connect to configured local PostgreSQL database")
	}
	defer pool.Close()

	ctx := context.Background()
	seeder := usecase.NewSeedContent(repository.NewContentSeed(pool))

	const totalSeedItems = 10
	first, err := seeder.Seed(ctx)
	if err != nil {
		t.Fatalf("first seed run: %v", err)
	}
	if first.TotalInserted+first.TotalSkipped != totalSeedItems {
		t.Fatalf("first seed processed %d items, want %d (inserted=%d skipped=%d)", first.TotalInserted+first.TotalSkipped, totalSeedItems, first.TotalInserted, first.TotalSkipped)
	}

	second, err := seeder.Seed(ctx)
	if err != nil {
		t.Fatalf("second seed run: %v", err)
	}
	if second.TotalInserted != 0 || second.TotalSkipped != totalSeedItems {
		t.Fatalf("second seed inserted=%d skipped=%d, want inserted=0 skipped=%d", second.TotalInserted, second.TotalSkipped, totalSeedItems)
	}

	expectedCounts := seedContentCounts{
		Author: 1, Categories: 1, Subtests: 1, Chapters: 1,
		Universities: 1, Majors: 2, BlogPosts: 1, Reviews: 1, Packages: 1,
	}
	counts := readSeedContentCounts(t, pool)
	if counts != expectedCounts {
		t.Fatalf("seed content counts = %+v, want %+v", counts, expectedCounts)
	}

	// The seed author must never be able to log in and must not be an admin.
	var role, passwordHash string
	var isActive bool
	if err := pool.QueryRow(ctx, `SELECT role::text, is_active, password_hash FROM users WHERE email = $1`, usecase.SeedContentAuthorEmail).Scan(&role, &isActive, &passwordHash); err != nil {
		t.Fatalf("read seed author: %v", err)
	}
	if role != "user" || isActive || passwordHash != usecase.SeedContentAuthorPasswordHash || auth.CheckPassword("seed-content-login-disabled", passwordHash) {
		t.Fatalf("seed author is not a disabled non-login user: role=%q active=%t", role, isActive)
	}

	// Published content must be readable through the public repository queries.
	lessons := usecase.NewLessons(repository.NewLessons(pool))
	subtests, err := lessons.PublicSubtests(ctx, usecase.SeedContentCategorySlug)
	foundSubtest := false
	for _, subtest := range subtests {
		if subtest.Slug == usecase.SeedContentSubtestSlug && subtest.Name != "" {
			foundSubtest = true
		}
	}
	if err != nil || !foundSubtest {
		t.Fatalf("public subtests missing seed subtest: len=%d err=%v", len(subtests), err)
	}
	chapters, err := lessons.PublicChapters(ctx, usecase.SeedContentCategorySlug, usecase.SeedContentSubtestSlug)
	foundChapter := false
	for _, item := range chapters {
		if item.Slug == usecase.SeedContentChapterSlug && item.IsPublished && item.Title != "" {
			foundChapter = true
		}
	}
	if err != nil || !foundChapter {
		t.Fatalf("public chapters missing published seed chapter: len=%d err=%v", len(chapters), err)
	}
	chapter, err := lessons.PublicChapter(ctx, usecase.SeedContentCategorySlug, usecase.SeedContentSubtestSlug, usecase.SeedContentChapterSlug)
	if err != nil {
		t.Fatalf("public chapter detail: %v", err)
	}
	if chapter.Chapter.Title != usecase.SeedContentChapterTitle || !strings.Contains(chapter.Chapter.Content, "<h2>Pengantar Penalaran Umum</h2>") || strings.Contains(strings.ToLower(chapter.Chapter.Content), "<script") {
		t.Fatalf("public seed chapter content is unexpected: %q", chapter.Chapter.Content)
	}

	universities := usecase.NewUniversities(repository.NewUniversities(pool))
	university, err := universities.GetPublic(ctx, usecase.SeedContentUniversitySlug)
	if err != nil {
		t.Fatalf("public university detail: %v", err)
	}
	if university.University.Name != usecase.SeedContentUniversityName || len(university.Majors) < 2 {
		t.Fatalf("public seed university or majors unexpected: name=%q majors=%d", university.University.Name, len(university.Majors))
	}
	degrees := map[string]bool{}
	for _, major := range university.Majors {
		degrees[major.Degree] = true
	}
	if !degrees["S1"] || !degrees["D3"] {
		t.Fatalf("public seed majors degrees = %v, want S1 and D3", degrees)
	}

	blog := usecase.NewBlogReviews(repository.NewBlogReviews(pool))
	post, err := blog.GetPublicPost(ctx, usecase.SeedContentBlogSlug)
	if err != nil {
		t.Fatalf("public blog post: %v", err)
	}
	if post.Status != "published" || post.PublishedAt == nil || post.AuthorName != usecase.SeedContentAuthorName ||
		!strings.Contains(post.Content, "<h2>Mulai dari target kecil</h2>") || strings.Contains(strings.ToLower(post.Content), "<script") {
		t.Fatalf("public seed blog post unexpected: status=%q published_at=%v author=%q", post.Status, post.PublishedAt, post.AuthorName)
	}

	var reviewID int64
	if err := pool.QueryRow(ctx, `
		SELECT id FROM reviews
		WHERE user_id IS NULL AND author_name = $1 AND author_school = $2`, usecase.SeedContentReviewAuthor, usecase.SeedContentReviewSchool).Scan(&reviewID); err != nil {
		t.Fatalf("read seed review id: %v", err)
	}
	review, err := blog.GetPublicReview(ctx, reviewID)
	if err != nil {
		t.Fatalf("public review: %v", err)
	}
	if review.Rating != 5 || review.AuthorName != usecase.SeedContentReviewAuthor || strings.TrimSpace(review.Content) == "" {
		t.Fatalf("public seed review unexpected: rating=%d author=%q", review.Rating, review.AuthorName)
	}

	packages := usecase.NewPackages(repository.NewPackages(pool))
	pkg, err := packages.GetPublic(ctx, usecase.SeedContentPackageSlug)
	if err != nil {
		t.Fatalf("public package: %v", err)
	}
	if pkg.Status != "active" || pkg.Price != usecase.SeedContentPackagePrice || pkg.OriginalPrice == nil || *pkg.OriginalPrice != usecase.SeedContentPackageOriginalPrice || pkg.DurationDays != usecase.SeedContentPackageDurationDays {
		t.Fatalf("public seed package unexpected: status=%q price=%d original=%v duration=%d", pkg.Status, pkg.Price, pkg.OriginalPrice, pkg.DurationDays)
	}

	// Simulate admin edits across every seeded content domain, then reseed.
	// The seeder must skip existing natural keys instead of overwriting them.
	suffix := uniqueSuffix(t)
	edited := "Diedit Admin " + suffix
	var origCategoryName, origSubtestName, origChapterTitle, origChapterContent string
	var origUniversityName, origMajorDescription string
	var origBlogTitle, origBlogContent, origReviewContent, origPackageName string
	if err := pool.QueryRow(ctx, `SELECT name FROM lesson_categories WHERE slug = $1`, usecase.SeedContentCategorySlug).Scan(&origCategoryName); err != nil {
		t.Fatalf("read original category name: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		SELECT s.name FROM lesson_subtests s JOIN lesson_categories c ON c.id = s.category_id
		WHERE c.slug = $1 AND s.slug = $2`, usecase.SeedContentCategorySlug, usecase.SeedContentSubtestSlug).Scan(&origSubtestName); err != nil {
		t.Fatalf("read original subtest name: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		SELECT ch.title, ch.content FROM lesson_chapters ch
		JOIN lesson_subtests s ON s.id = ch.subtest_id JOIN lesson_categories c ON c.id = s.category_id
		WHERE c.slug = $1 AND s.slug = $2 AND ch.slug = $3`,
		usecase.SeedContentCategorySlug, usecase.SeedContentSubtestSlug, usecase.SeedContentChapterSlug).Scan(&origChapterTitle, &origChapterContent); err != nil {
		t.Fatalf("read original chapter: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT name FROM universities WHERE slug = $1`, usecase.SeedContentUniversitySlug).Scan(&origUniversityName); err != nil {
		t.Fatalf("read original university name: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		SELECT m.description FROM majors m JOIN universities u ON u.id = m.university_id
		WHERE u.slug = $1 AND m.name = $2 AND m.degree = 'S1'`, usecase.SeedContentUniversitySlug, usecase.SeedContentMajorS1Name).Scan(&origMajorDescription); err != nil {
		t.Fatalf("read original major description: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT title, content FROM blog_posts WHERE slug = $1`, usecase.SeedContentBlogSlug).Scan(&origBlogTitle, &origBlogContent); err != nil {
		t.Fatalf("read original blog post: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT content FROM reviews WHERE id = $1`, reviewID).Scan(&origReviewContent); err != nil {
		t.Fatalf("read original review content: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT name FROM packages WHERE slug = $1`, usecase.SeedContentPackageSlug).Scan(&origPackageName); err != nil {
		t.Fatalf("read original package name: %v", err)
	}

	defer func() {
		stmts := []struct {
			query string
			args  []any
		}{
			{`UPDATE lesson_categories SET name = $2 WHERE slug = $1`, []any{usecase.SeedContentCategorySlug, origCategoryName}},
			{`UPDATE lesson_subtests SET name = $3 WHERE slug = $2 AND category_id = (SELECT id FROM lesson_categories WHERE slug = $1)`, []any{usecase.SeedContentCategorySlug, usecase.SeedContentSubtestSlug, origSubtestName}},
			{`UPDATE lesson_chapters SET title = $4, content = $5 WHERE slug = $3 AND subtest_id = (SELECT s.id FROM lesson_subtests s JOIN lesson_categories c ON c.id = s.category_id WHERE c.slug = $1 AND s.slug = $2)`, []any{usecase.SeedContentCategorySlug, usecase.SeedContentSubtestSlug, usecase.SeedContentChapterSlug, origChapterTitle, origChapterContent}},
			{`UPDATE universities SET name = $2 WHERE slug = $1`, []any{usecase.SeedContentUniversitySlug, origUniversityName}},
			{`UPDATE majors SET description = $3 WHERE name = $2 AND degree = 'S1' AND university_id = (SELECT id FROM universities WHERE slug = $1)`, []any{usecase.SeedContentUniversitySlug, usecase.SeedContentMajorS1Name, origMajorDescription}},
			{`UPDATE blog_posts SET title = $2, content = $3 WHERE slug = $1`, []any{usecase.SeedContentBlogSlug, origBlogTitle, origBlogContent}},
			{`UPDATE reviews SET content = $2 WHERE id = $1`, []any{reviewID, origReviewContent}},
			{`UPDATE packages SET name = $2 WHERE slug = $1`, []any{usecase.SeedContentPackageSlug, origPackageName}},
		}
		for _, stmt := range stmts {
			if _, err := pool.Exec(ctx, stmt.query, stmt.args...); err != nil {
				t.Errorf("restore seed content fixture: %v", err)
			}
		}
	}()

	edits := []struct {
		query string
		args  []any
	}{
		{`UPDATE lesson_categories SET name = $2 WHERE slug = $1`, []any{usecase.SeedContentCategorySlug, edited + " Category"}},
		{`UPDATE lesson_subtests SET name = $3 WHERE slug = $2 AND category_id = (SELECT id FROM lesson_categories WHERE slug = $1)`, []any{usecase.SeedContentCategorySlug, usecase.SeedContentSubtestSlug, edited + " Subtest"}},
		{`UPDATE lesson_chapters SET title = $4, content = $5 WHERE slug = $3 AND subtest_id = (SELECT s.id FROM lesson_subtests s JOIN lesson_categories c ON c.id = s.category_id WHERE c.slug = $1 AND s.slug = $2)`, []any{usecase.SeedContentCategorySlug, usecase.SeedContentSubtestSlug, usecase.SeedContentChapterSlug, edited + " Chapter", "<p>" + edited + " chapter</p>"}},
		{`UPDATE universities SET name = $2 WHERE slug = $1`, []any{usecase.SeedContentUniversitySlug, edited + " University"}},
		{`UPDATE majors SET description = $3 WHERE name = $2 AND degree = 'S1' AND university_id = (SELECT id FROM universities WHERE slug = $1)`, []any{usecase.SeedContentUniversitySlug, usecase.SeedContentMajorS1Name, edited + " Major"}},
		{`UPDATE blog_posts SET title = $2, content = $3 WHERE slug = $1`, []any{usecase.SeedContentBlogSlug, edited + " Blog", "<p>" + edited + " blog</p>"}},
		{`UPDATE reviews SET content = $2 WHERE id = $1`, []any{reviewID, edited + " Review"}},
		{`UPDATE packages SET name = $2 WHERE slug = $1`, []any{usecase.SeedContentPackageSlug, edited + " Package"}},
	}
	for _, edit := range edits {
		if _, err := pool.Exec(ctx, edit.query, edit.args...); err != nil {
			t.Fatalf("simulate admin edit: %v", err)
		}
	}

	third, err := seeder.Seed(ctx)
	if err != nil {
		t.Fatalf("seed after admin edits: %v", err)
	}
	if third.TotalInserted != 0 || third.TotalSkipped != totalSeedItems {
		t.Fatalf("seed after admin edits inserted=%d skipped=%d, want inserted=0 skipped=%d", third.TotalInserted, third.TotalSkipped, totalSeedItems)
	}
	if got := readSeedContentCounts(t, pool); got != expectedCounts {
		t.Fatalf("counts after admin edits + reseed = %+v, want %+v", got, expectedCounts)
	}

	checks := []struct {
		label string
		query string
		args  []any
		want  string
	}{
		{"category name", `SELECT name FROM lesson_categories WHERE slug = $1`, []any{usecase.SeedContentCategorySlug}, edited + " Category"},
		{"subtest name", `SELECT s.name FROM lesson_subtests s JOIN lesson_categories c ON c.id = s.category_id WHERE c.slug = $1 AND s.slug = $2`, []any{usecase.SeedContentCategorySlug, usecase.SeedContentSubtestSlug}, edited + " Subtest"},
		{"chapter title", `SELECT ch.title FROM lesson_chapters ch JOIN lesson_subtests s ON s.id = ch.subtest_id JOIN lesson_categories c ON c.id = s.category_id WHERE c.slug = $1 AND s.slug = $2 AND ch.slug = $3`, []any{usecase.SeedContentCategorySlug, usecase.SeedContentSubtestSlug, usecase.SeedContentChapterSlug}, edited + " Chapter"},
		{"chapter content", `SELECT ch.content FROM lesson_chapters ch JOIN lesson_subtests s ON s.id = ch.subtest_id JOIN lesson_categories c ON c.id = s.category_id WHERE c.slug = $1 AND s.slug = $2 AND ch.slug = $3`, []any{usecase.SeedContentCategorySlug, usecase.SeedContentSubtestSlug, usecase.SeedContentChapterSlug}, "<p>" + edited + " chapter</p>"},
		{"university name", `SELECT name FROM universities WHERE slug = $1`, []any{usecase.SeedContentUniversitySlug}, edited + " University"},
		{"major description", `SELECT m.description FROM majors m JOIN universities u ON u.id = m.university_id WHERE u.slug = $1 AND m.name = $2 AND m.degree = 'S1'`, []any{usecase.SeedContentUniversitySlug, usecase.SeedContentMajorS1Name}, edited + " Major"},
		{"blog title", `SELECT title FROM blog_posts WHERE slug = $1`, []any{usecase.SeedContentBlogSlug}, edited + " Blog"},
		{"blog content", `SELECT content FROM blog_posts WHERE slug = $1`, []any{usecase.SeedContentBlogSlug}, "<p>" + edited + " blog</p>"},
		{"review content", `SELECT content FROM reviews WHERE id = $1`, []any{reviewID}, edited + " Review"},
		{"package name", `SELECT name FROM packages WHERE slug = $1`, []any{usecase.SeedContentPackageSlug}, edited + " Package"},
	}
	for _, check := range checks {
		var got string
		if err := pool.QueryRow(ctx, check.query, check.args...).Scan(&got); err != nil {
			t.Fatalf("read edited %s: %v", check.label, err)
		}
		if got != check.want {
			t.Fatalf("seed overwrote admin edit for %s: got %q, want %q", check.label, got, check.want)
		}
	}
}

func readSeedContentCounts(t *testing.T, pool *pgxpool.Pool) seedContentCounts {
	t.Helper()
	ctx := context.Background()
	var counts seedContentCounts
	count := func(query string, args ...any) int {
		t.Helper()
		var value int
		if err := pool.QueryRow(ctx, query, args...).Scan(&value); err != nil {
			t.Fatalf("count seed content: %v", err)
		}
		return value
	}
	counts.Author = count(`SELECT count(*) FROM users WHERE email = $1`, usecase.SeedContentAuthorEmail)
	counts.Categories = count(`SELECT count(*) FROM lesson_categories WHERE slug = $1`, usecase.SeedContentCategorySlug)
	counts.Subtests = count(`
		SELECT count(*) FROM lesson_subtests s JOIN lesson_categories c ON c.id = s.category_id
		WHERE c.slug = $1 AND s.slug = $2`, usecase.SeedContentCategorySlug, usecase.SeedContentSubtestSlug)
	counts.Chapters = count(`
		SELECT count(*) FROM lesson_chapters ch
		JOIN lesson_subtests s ON s.id = ch.subtest_id JOIN lesson_categories c ON c.id = s.category_id
		WHERE c.slug = $1 AND s.slug = $2 AND ch.slug = $3`,
		usecase.SeedContentCategorySlug, usecase.SeedContentSubtestSlug, usecase.SeedContentChapterSlug)
	counts.Universities = count(`SELECT count(*) FROM universities WHERE slug = $1`, usecase.SeedContentUniversitySlug)
	counts.Majors = count(`
		SELECT count(*) FROM majors m JOIN universities u ON u.id = m.university_id
		WHERE u.slug = $1`, usecase.SeedContentUniversitySlug)
	counts.BlogPosts = count(`SELECT count(*) FROM blog_posts WHERE slug = $1`, usecase.SeedContentBlogSlug)
	counts.Reviews = count(`
		SELECT count(*) FROM reviews
		WHERE user_id IS NULL AND author_name = $1 AND author_school = $2`,
		usecase.SeedContentReviewAuthor, usecase.SeedContentReviewSchool)
	counts.Packages = count(`SELECT count(*) FROM packages WHERE slug = $1`, usecase.SeedContentPackageSlug)
	return counts
}
