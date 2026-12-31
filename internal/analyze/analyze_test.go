package analyze

import (
	"math"
	"testing"
	"time"

	"github.com/mekala27-45/adoptiongrid/internal/model"
)

func TestMondayOf(t *testing.T) {
	// 2026-01-05 is a Monday, 2026-01-11 the Sunday of the same week.
	for day := 5; day <= 11; day++ {
		got := mondayOf(time.Date(2026, 1, day, 23, 0, 0, 0, time.UTC))
		if got.Day() != 5 {
			t.Fatalf("day %d mapped to %v", day, got)
		}
	}
}

func TestMedianAndPercentile(t *testing.T) {
	if median(nil) != 0 || percentile(nil, 0.9) != 0 {
		t.Fatal("empty input must give zero")
	}
	if median([]float64{3, 1, 2}) != 2 {
		t.Fatal("odd median wrong")
	}
	if median([]float64{1, 2}) != 1.5 {
		t.Fatal("even median wrong")
	}
	if percentile([]float64{0, 0, 1, 1, 8}, 0.9) != 8 {
		t.Fatal("nearest rank p90 wrong")
	}
}

func TestActivationFallbackWindow(t *testing.T) {
	base := time.Date(2026, 1, 5, 10, 0, 0, 0, time.UTC)
	events := []model.Event{
		{UserID: "early", Name: "signup", Time: base},
		{UserID: "early", Feature: "search", Name: "used", Time: base.AddDate(0, 0, 3)},
		{UserID: "late", Name: "signup", Time: base},
		{UserID: "late", Feature: "search", Name: "used", Time: base.AddDate(0, 0, 20)},
	}
	r := Analyze(events, 0, model.Defaults())
	if r.ActivatedUsers != 1 || math.Abs(r.ActivationRate-0.5) > 1e-9 {
		t.Fatalf("fallback activation wrong: %+v", r)
	}
}

func TestPrioritySaveDetection(t *testing.T) {
	base := time.Date(2026, 1, 5, 10, 0, 0, 0, time.UTC)
	var events []model.Event
	// Power user active 10 days, then silent while data runs 40 more days.
	for d := 0; d < 10; d++ {
		events = append(events, model.Event{
			UserID: "power", Feature: "search", Name: "used", Segment: "pro",
			Time: base.AddDate(0, 0, d),
		})
	}
	events = append(events, model.Event{
		UserID: "stayer", Feature: "search", Name: "used", Segment: "pro",
		Time: base.AddDate(0, 0, 50),
	})
	r := Analyze(events, 0, model.Defaults())
	if len(r.PrioritySaves) != 1 || !r.PrioritySaves[0].WasPowerUser {
		t.Fatalf("priority save missing: %+v", r.PrioritySaves)
	}
}
