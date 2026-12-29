package entity

import "time"

type BlogPost struct {
	ID            int64
	AuthorID      int64
	AuthorName    string
	Slug          string
	Title         string
	Excerpt       *string
	Content       string
	CoverImageURL *string
	Status        string
	PublishedAt   *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type BlogPostUpdate struct {
	Slug             *string
	Title            *string
	ExcerptSet       bool
	Excerpt          *string
	Content          *string
	CoverImageURLSet bool
	CoverImageURL    *string
	Status           *string
	PublishedAtSet   bool
	PublishedAt      *time.Time
}

type Review struct {
	ID           int64
	UserID       *int64
	AuthorName   string
	AuthorSchool *string
	Rating       int
	Content      string
	IsPublished  bool
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type ReviewUpdate struct {
	UserIDSet       bool
	UserID          *int64
	AuthorName      *string
	AuthorSchoolSet bool
	AuthorSchool    *string
	Rating          *int
	Content         *string
	IsPublished     *bool
}
