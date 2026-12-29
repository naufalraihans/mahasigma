package entity

import "time"

type Package struct {
	ID            int64
	Slug          string
	Name          string
	Description   *string
	Price         int
	OriginalPrice *int
	DurationDays  int
	CoverImageURL *string
	Status        string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type PackageTryout struct {
	ID     int64
	Slug   string
	Title  string
	IsFree bool
}

type PackageWithTryouts struct {
	Package
	TryoutCount int
	Tryouts     []PackageTryout
}

type PackageUpdate struct {
	Slug             *string
	Name             *string
	DescriptionSet   bool
	Description      *string
	Price            *int
	OriginalPriceSet bool
	OriginalPrice    *int
	DurationDays     *int
	CoverImageURLSet bool
	CoverImageURL    *string
	Status           *string
}
