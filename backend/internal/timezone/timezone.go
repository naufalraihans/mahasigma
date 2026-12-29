package timezone

import "time"

const (
	OffsetSeconds      = 7 * 60 * 60
	PostgreSQLLocation = "Etc/GMT-7"
)

var GMT7 = time.FixedZone("GMT+7", OffsetSeconds)

func UseGMT7() {
	time.Local = GMT7
}

func Now() time.Time {
	return time.Now().In(GMT7)
}

func InGMT7(value time.Time) time.Time {
	return value.In(GMT7)
}
