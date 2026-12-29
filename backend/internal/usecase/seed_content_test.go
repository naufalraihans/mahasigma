package usecase

import (
	"strings"
	"testing"

	"mahasigma/backend/internal/auth"
)

func TestSeedContentPlanIsSafeAndValid(t *testing.T) {
	plan := seedContentPlan()

	if !strings.HasSuffix(plan.Author.Email, ".invalid") {
		t.Fatalf("seed author email %q does not use the reserved .invalid domain", plan.Author.Email)
	}
	if auth.CheckPassword("seed-content-login-disabled", plan.Author.PasswordHash) {
		t.Fatal("seed author password hash unexpectedly accepts a password")
	}

	if plan.LessonCategory.Slug == "" || plan.LessonSubtest.Slug == "" || plan.LessonChapter.Slug == "" {
		t.Fatal("seed lesson natural keys must be nonempty")
	}
	if !plan.LessonChapter.IsPublished {
		t.Fatal("seed lesson chapter must be published")
	}
	for name, content := range map[string]string{
		"chapter": plan.LessonChapter.Content,
		"blog":    plan.BlogPost.Content,
	} {
		lower := strings.ToLower(content)
		for _, forbidden := range []string{"<script", "onclick", "javascript:", "onerror", "<iframe"} {
			if strings.Contains(lower, forbidden) {
				t.Fatalf("%s seed content contains unsafe markup %q", name, forbidden)
			}
		}
		if !strings.Contains(content, "<h2>") || !strings.Contains(content, "<p>") {
			t.Fatalf("%s seed content lost approved markup", name)
		}
	}

	if plan.University.Slug == "" || len(plan.Majors) != 2 {
		t.Fatal("seed university must have a slug and two sample majors")
	}
	degrees := map[string]bool{}
	for _, major := range plan.Majors {
		if major.Name == "" || (major.Degree != "S1" && major.Degree != "D3") {
			t.Fatalf("seed major %q has invalid degree %q", major.Name, major.Degree)
		}
		degrees[major.Degree] = true
	}
	if !degrees["S1"] || !degrees["D3"] {
		t.Fatal("seed majors must cover S1 and D3")
	}

	if plan.BlogPost.Slug == "" || plan.BlogPost.Status != "published" || strings.TrimSpace(plan.BlogPost.Title) == "" {
		t.Fatal("seed blog post must be a complete published post")
	}
	if plan.Review.Rating != 5 || !plan.Review.IsPublished || strings.TrimSpace(plan.Review.AuthorName) == "" || strings.TrimSpace(plan.Review.Content) == "" {
		t.Fatal("seed review must be a complete published 5-star review")
	}
	if plan.Package.Slug == "" || plan.Package.Status != "active" || plan.Package.Price <= 0 || plan.Package.DurationDays <= 0 || plan.Package.OriginalPrice < plan.Package.Price {
		t.Fatal("seed package must satisfy active pricing and duration constraints")
	}
}
