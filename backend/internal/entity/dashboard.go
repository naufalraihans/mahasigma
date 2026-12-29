package entity

type SubtestScore struct {
	Subtest      string
	AverageScore float64
	Correct      int
	Total        int
}

type UserDashboard struct {
	AttemptsTotal      int
	BestScore          *float64
	Attempts           []TryoutAttempt
	ActiveEntitlements []Entitlement
	SubtestScores      []SubtestScore
}

type AdminDashboard struct {
	UsersTotal      int
	TryoutsTotal    int
	QuestionsTotal  int
	OrdersPaidTotal int
	RevenueTotal    int64
	PendingOrders   int
}
