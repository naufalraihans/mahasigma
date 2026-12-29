package entity

import "time"

type LessonCategory struct {
	ID          int64
	Slug        string
	Name        string
	Description *string
	OrderIndex  int
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type LessonSubtest struct {
	ID          int64
	CategoryID  int64
	Slug        string
	Name        string
	Description *string
	OrderIndex  int
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type LessonChapter struct {
	ID          int64
	SubtestID   int64
	Slug        string
	Title       string
	Content     string
	OrderIndex  int
	IsPublished bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type LessonCategoryRef struct {
	ID   int64
	Slug string
	Name string
}

type LessonSubtestRef struct {
	ID   int64
	Slug string
	Name string
}

type LessonChapterDetail struct {
	Chapter  LessonChapter
	Subtest  LessonSubtestRef
	Category LessonCategoryRef
}
