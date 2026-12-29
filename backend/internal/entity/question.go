package entity

import "time"

type QuestionOption struct {
	ID         int64
	Label      string
	Content    string
	IsCorrect  bool
	OrderIndex int
}

type Question struct {
	ID          int64
	TryoutID    int64
	OrderIndex  int
	Subtest     string
	Type        string
	Status      string
	Stem        string
	Explanation *string
	ShortAnswer *string
	CreatedBy   *int64
	Options     []QuestionOption
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type QuestionUpdate struct {
	SubtestSet     bool
	Subtest        string
	TypeSet        bool
	Type           string
	StatusSet      bool
	Status         string
	StemSet        bool
	Stem           string
	ExplanationSet bool
	Explanation    *string
	ShortAnswerSet bool
	ShortAnswer    *string
	OptionsSet     bool
	Options        []QuestionOption
}

type QuestionFilter struct {
	TryoutID int64
	Subtest  string
	Type     string
	Status   string
	Query    string
}

type QuestionPage struct {
	Items      []Question
	Page       int
	PerPage    int
	Total      int
	TotalPages int
}
