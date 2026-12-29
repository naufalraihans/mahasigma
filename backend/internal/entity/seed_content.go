package entity

type SeedContentCount struct {
	Inserted int `json:"inserted"`
	Skipped  int `json:"skipped"`
}

type SeedContentResult struct {
	Author           SeedContentCount `json:"author"`
	LessonCategories SeedContentCount `json:"lesson_categories"`
	LessonSubtests   SeedContentCount `json:"lesson_subtests"`
	LessonChapters   SeedContentCount `json:"lesson_chapters"`
	Universities     SeedContentCount `json:"universities"`
	Majors           SeedContentCount `json:"majors"`
	BlogPosts        SeedContentCount `json:"blog_posts"`
	Reviews          SeedContentCount `json:"reviews"`
	Packages         SeedContentCount `json:"packages"`
	TotalInserted    int              `json:"total_inserted"`
	TotalSkipped     int              `json:"total_skipped"`
}

type SeedContentPlan struct {
	Author         SeedContentAuthor
	LessonCategory SeedContentLessonCategory
	LessonSubtest  SeedContentLessonSubtest
	LessonChapter  SeedContentLessonChapter
	University     SeedContentUniversity
	Majors         []SeedContentMajor
	BlogPost       SeedContentBlogPost
	Review         SeedContentReview
	Package        SeedContentPackage
}

type SeedContentAuthor struct {
	Email        string
	PasswordHash string
	Name         string
}

type SeedContentLessonCategory struct {
	Slug        string
	Name        string
	Description string
	OrderIndex  int
}

type SeedContentLessonSubtest struct {
	Slug        string
	Name        string
	Description string
	OrderIndex  int
}

type SeedContentLessonChapter struct {
	Slug        string
	Title       string
	Content     string
	OrderIndex  int
	IsPublished bool
}

type SeedContentUniversity struct {
	Slug        string
	Name        string
	ShortName   string
	City        string
	Province    string
	WebsiteURL  string
	Description string
}

type SeedContentMajor struct {
	Name        string
	Degree      string
	Description string
}

type SeedContentBlogPost struct {
	Slug    string
	Title   string
	Excerpt string
	Content string
	Status  string
}

type SeedContentReview struct {
	AuthorName   string
	AuthorSchool string
	Rating       int
	Content      string
	IsPublished  bool
}

type SeedContentPackage struct {
	Slug          string
	Name          string
	Description   string
	Price         int
	OriginalPrice int
	DurationDays  int
	Status        string
}
