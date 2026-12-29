package entity

import "time"

type AttemptOptionSnapshot struct {
	ID         int64  `json:"id"`
	Label      string `json:"label"`
	Content    string `json:"content"`
	IsCorrect  bool   `json:"is_correct"`
	OrderIndex int    `json:"order_index"`
}

type QuestionSnapshot struct {
	QuestionID  int64                   `json:"question_id"`
	OrderIndex  int                     `json:"order_index"`
	Subtest     string                  `json:"subtest"`
	Type        string                  `json:"type"`
	Stem        string                  `json:"stem"`
	Explanation *string                 `json:"explanation"`
	ShortAnswer *string                 `json:"short_answer"`
	Weight      float64                 `json:"weight"`
	Options     []AttemptOptionSnapshot `json:"options"`
}

type AttemptAnswer struct {
	QuestionID int64
	Answer     []string
	IsCorrect  *bool
	Score      *float64
	AnsweredAt time.Time
	UpdatedAt  time.Time
}

type AnswerSaveResult struct {
	AttemptAnswer
	ExpiresAt        *time.Time
	SubtestExpiresAt *time.Time
	CurrentSubtest   *string
	ServerTime       time.Time
	Status           string
}

// AttemptSubtest is the immutable per-attempt snapshot of one configured
// tryout subtest and its independent timer.
type AttemptSubtest struct {
	ID              int64
	Subtest         string
	OrderIndex      int
	DurationMinutes int
	Status          string
	StartedAt       *time.Time
	ExpiresAt       *time.Time
	EndedAt         *time.Time
	QuestionCount   int
}

type TryoutAttempt struct {
	ID              int64
	UserID          int64
	TryoutID        int64
	TryoutSlug      string
	TryoutTitle     string
	Status          string
	StartedAt       time.Time
	ExpiresAt       *time.Time
	SubmittedAt     *time.Time
	Score           *float64
	CorrectCount    *int
	TotalQuestions  int
	ScoreBreakdown  map[string]any
	ServerTime      time.Time
	DurationMinutes int
	CurrentSubtest  *string
	Subtests        []AttemptSubtest
	Questions       []QuestionSnapshot
	Answers         []AttemptAnswer
}

type AttemptScore struct {
	Score          float64
	CorrectCount   int
	TotalQuestions int
	Breakdown      map[string]any
	Answers        map[int64]bool
}

type AttemptFilter struct {
	TryoutID *int64
	Status   string
}

type AttemptPage struct {
	Items      []TryoutAttempt
	Page       int
	PerPage    int
	Total      int
	TotalPages int
}
