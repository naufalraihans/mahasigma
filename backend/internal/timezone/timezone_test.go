package timezone

import (
	"testing"
	"time"
)

func TestGMT7ConversionPreservesInstant(t *testing.T) {
	instant := time.Date(2026, time.December, 18, 3, 15, 0, 123_000_000, time.UTC)
	converted := InGMT7(instant)
	_, offset := converted.Zone()
	if offset != 25_200 {
		t.Fatalf("GMT+7 offset = %d seconds, want 25200", offset)
	}
	if !converted.Equal(instant) {
		t.Fatalf("timezone conversion changed instant: before=%s after=%s", instant, converted)
	}
	if got := converted.Format(time.RFC3339Nano); !containsOffset(got) {
		t.Fatalf("formatted timestamp = %q, want +07:00", got)
	}
}

func TestNowUsesFixedGMT7(t *testing.T) {
	_, offset := Now().Zone()
	if offset != 25_200 {
		t.Fatalf("Now() offset = %d seconds, want 25200", offset)
	}
}

func containsOffset(value string) bool {
	return len(value) >= len("+07:00") && value[len(value)-len("+07:00"):] == "+07:00"
}
