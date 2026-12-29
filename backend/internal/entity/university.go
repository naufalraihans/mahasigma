package entity

import "time"

type University struct {
	ID          int64
	Slug        string
	Name        string
	ShortName   *string
	City        *string
	Province    *string
	LogoURL     *string
	WebsiteURL  *string
	Description *string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type Major struct {
	ID           int64
	UniversityID int64
	Name         string
	Degree       string
	Description  *string
	PassingGrade *float64
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type UniversityWithMajors struct {
	University University
	Majors     []Major
}

type UniversityUpdate struct {
	Slug           *string
	Name           *string
	ShortNameSet   bool
	ShortName      *string
	CitySet        bool
	City           *string
	ProvinceSet    bool
	Province       *string
	LogoURLSet     bool
	LogoURL        *string
	WebsiteURLSet  bool
	WebsiteURL     *string
	DescriptionSet bool
	Description    *string
}

type MajorUpdate struct {
	Name            *string
	Degree          *string
	DescriptionSet  bool
	Description     *string
	PassingGradeSet bool
	PassingGrade    *float64
}
