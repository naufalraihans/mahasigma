package entity

import "time"

type Tryout struct {
	ID              int64
	Slug            string
	Title           string
	Description     *string
	DurationMinutes int
	IsFree          bool
	Status          string
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Questions       []TryoutQuestion
	Subtests        []TryoutSubtest
}

// TryoutSubtest is one admin-configured, independently timed section of a
// tryout. QuestionCount is derived from questions whose subtest label matches
// Name.
type TryoutSubtest struct {
	ID              int64
	Name            string
	DurationMinutes int
	OrderIndex      int
	QuestionCount   int
}

type TryoutQuestion struct {
	ID         int64
	Subtest    string
	Type       string
	Status     string
	OrderIndex int
}

type TryoutUpdate struct {
	Slug            *string
	Title           *string
	DescriptionSet  bool
	Description     *string
	DurationMinutes *int
	IsFree          *bool
	Status          *string
}

type TryoutPage struct {
	Items      []Tryout
	Page       int
	PerPage    int
	Total      int
	TotalPages int
}

type UserTryoutAccess struct {
	Tryout
	HasAccess   bool
	LastAttempt *TryoutAttempt
}

type UserTryoutDetail struct {
	Tryout
	HasAccess       bool
	ActiveAttemptID *int64
	Attempts        []TryoutAttempt
}
