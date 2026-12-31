// Package eval runs labeled gates against a hand-built dataset whose
// adoption, cohort, funnel, and churn numbers are known exactly, plus
// parser and refusal checks. A gate failure means a real regression, not
// a flaky sample.
package eval

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/mekala27-45/adoptiongrid/internal/analyze"
	"github.com/mekala27-45/adoptiongrid/internal/export"
	"github.com/mekala27-45/adoptiongrid/internal/ingest"
	"github.com/mekala27-45/adoptiongrid/internal/model"
	"github.com/mekala27-45/adoptiongrid/internal/sample"
)

// Result is one gate outcome.
type Result struct {
	Name   string
	Passed bool
	Detail string
}

func close(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// Crafted returns the labeled dataset. Day 0 is Monday 2026-01-05.
// Cohort week 0 holds u1 to u4, cohort week 1 holds u5 and u6, and the
// data ends on day 29 so the last cohort week is immature on purpose.
func Crafted() []model.Event {
	base := time.Date(2026, 1, 5, 10, 0, 0, 0, time.UTC)
	day := func(n int) time.Time { return base.AddDate(0, 0, n) }
	ev := func(user, feature, name, segment string, d int) model.Event {
		return model.Event{UserID: user, Feature: feature, Name: name, Segment: segment, Time: day(d)}
	}
	return []model.Event{
		ev("u1", "", "signup", "pro", 0), ev("u1", "", "activated", "pro", 0),
		ev("u1", "search", "used", "pro", 0), ev("u1", "search", "used", "pro", 7),
		ev("u1", "search", "used", "pro", 14), ev("u1", "search", "used", "pro", 21),
		ev("u1", "exports", "used", "pro", 2), ev("u1", "exports", "used", "pro", 9),
		ev("u2", "", "signup", "pro", 0), ev("u2", "", "activated", "pro", 1),
		ev("u2", "search", "used", "pro", 0), ev("u2", "search", "used", "pro", 7),
		ev("u3", "", "signup", "free", 0), ev("u3", "search", "used", "free", 1),
		ev("u4", "", "signup", "free", 0),
		ev("u5", "", "signup", "team", 7), ev("u5", "", "activated", "team", 7),
		ev("u5", "search", "used", "team", 8),
		ev("u5", "exports", "used", "team", 8), ev("u5", "exports", "used", "team", 15),
		ev("u5", "exports", "used", "team", 22), ev("u5", "exports", "used", "team", 29),
		ev("u6", "", "signup", "free", 7), ev("u6", "search", "used", "free", 15),
	}
}

func craftedConfig() model.Config {
	cfg := model.Defaults()
	cfg.ActivationEvent = "activated"
	cfg.PowerMinActiveDays = 4
	return cfg
}

// Run executes every gate.
func Run() []Result {
	var results []Result
	gate := func(name string, passed bool, detail string) {
		results = append(results, Result{Name: name, Passed: passed, Detail: detail})
	}
	r := analyze.Analyze(Crafted(), 0, craftedConfig())

	gate("headline counts", r.Users == 6 && r.FeatureEvents == 15 && r.Events == 24,
		fmt.Sprintf("users %d feature events %d events %d", r.Users, r.FeatureEvents, r.Events))
	gate("activation exact", r.ActivatedUsers == 3 && close(r.ActivationRate, 0.5),
		fmt.Sprintf("activated %d rate %.3f", r.ActivatedUsers, r.ActivationRate))
	funnelOK := len(r.Funnel) == 4 && r.Funnel[0].Users == 6 && r.Funnel[1].Users == 3 &&
		r.Funnel[2].Users == 3 && r.Funnel[3].Users == 2
	gate("funnel nested exact", funnelOK, fmt.Sprintf("funnel %+v", r.Funnel))

	var search, exports *model.FeatureReport
	for i := range r.Features {
		switch r.Features[i].Feature {
		case "search":
			search = &r.Features[i]
		case "exports":
			exports = &r.Features[i]
		}
	}
	gate("search adoption exact", search != nil && search.Adopters == 5 &&
		close(search.AdoptionRate, 5.0/6) && search.RepeatUsers == 2 &&
		close(search.RepeatRate, 0.4) && search.PowerUsers == 1 && search.AtRiskAdopters == 2,
		fmt.Sprintf("search %+v", search))
	gate("search time to adopt exact", search != nil &&
		close(search.MedianAdoptDay, 1) && close(search.P90AdoptDay, 8),
		fmt.Sprintf("median %.1f p90 %.1f", search.MedianAdoptDay, search.P90AdoptDay))
	gate("exports adoption exact", exports != nil && exports.Adopters == 2 &&
		close(exports.AdoptionRate, 1.0/3) && exports.RepeatUsers == 2 &&
		close(exports.MedianAdoptDay, 1.5) && close(exports.P90AdoptDay, 2) &&
		exports.PowerUsers == 1 && exports.AtRiskAdopters == 0,
		fmt.Sprintf("exports %+v", exports))
	gate("features ranked by adoption", len(r.Features) == 2 && r.Features[0].Feature == "search",
		fmt.Sprintf("first %s", r.Features[0].Feature))

	cohortOK := len(r.Cohorts) == 2 && r.Cohorts[0].Users == 4 && r.Cohorts[1].Users == 2 &&
		len(r.Cohorts[0].Cells) == 5 && len(r.Cohorts[1].Cells) == 4
	if cohortOK {
		c0, c1 := r.Cohorts[0].Cells, r.Cohorts[1].Cells
		cohortOK = close(*c0[0], 0.75) && close(*c0[1], 0.5) && close(*c0[2], 0.25) &&
			close(*c0[3], 0.25) && c0[4] == nil &&
			close(*c1[0], 0.5) && close(*c1[1], 1.0) && close(*c1[2], 0.5) && c1[3] == nil
	}
	gate("cohort grid exact with censored cells", cohortOK,
		fmt.Sprintf("cohorts %+v", r.Cohorts))
	curveOK := len(r.RetentionCurve) == 4 && close(*r.RetentionCurve[0], 4.0/6) &&
		close(*r.RetentionCurve[1], 4.0/6) && close(*r.RetentionCurve[2], 2.0/6) &&
		close(*r.RetentionCurve[3], 0.25)
	gate("weighted retention curve exact", curveOK, fmt.Sprintf("curve %v", r.RetentionCurve))

	segOK := len(r.Segments) == 3
	if segOK {
		byName := map[string]model.SegmentReport{}
		for _, s := range r.Segments {
			byName[s.Segment] = s
		}
		segOK = byName["free"].Users == 3 && close(byName["free"].ActivationRate, 0) &&
			close(byName["free"].FeatureRates["search"], 2.0/3) && byName["free"].HighRisk == 2 &&
			byName["pro"].Users == 2 && close(byName["pro"].ActivationRate, 1) &&
			byName["pro"].HighRisk == 1 && byName["team"].Users == 1
	}
	gate("segment splits exact", segOK, fmt.Sprintf("segments %+v", r.Segments))

	gate("power users exact", r.PowerUsers == 2 && close(r.PowerShare, 11.0/15),
		fmt.Sprintf("power %d share %.3f", r.PowerUsers, r.PowerShare))
	gate("churn tiers exact", r.HighRisk == 3 && r.MediumRisk == 1 && len(r.PrioritySaves) == 0,
		fmt.Sprintf("high %d medium %d saves %d", r.HighRisk, r.MediumRisk, len(r.PrioritySaves)))
	riskOK := len(r.TopAtRisk) == 4 && r.TopAtRisk[0].InactiveDays == 29 &&
		r.TopAtRisk[3].InactiveDays == 14
	for _, u := range r.TopAtRisk {
		if !strings.HasPrefix(u.UserHash, "u_") || len(u.UserHash) != 12 {
			riskOK = false
		}
	}
	gate("at risk ranked and hashed", riskOK, fmt.Sprintf("top %+v", r.TopAtRisk))

	md := export.Markdown(r)
	gate("exports carry no raw user ids",
		!strings.Contains(md, "| u1 |") && !strings.Contains(export.HTML(r), ">u1<") &&
			strings.Contains(md, "pending"),
		"markdown and html checked")

	// Parser gates.
	csvData := "user_id,feature,event,timestamp,segment\n" +
		"u1,search,used,2026-01-05,pro\nu1,search,used,2026-01-05,pro\n" +
		"u2,,signup,2026-01-06,free\n"
	events, dupes, err := ingest.Parse([]byte(csvData))
	gate("csv parse with dedupe", err == nil && len(events) == 2 && dupes == 1,
		fmt.Sprintf("events %d dupes %d err %v", len(events), dupes, err))

	jsonl := "{\"user_id\":\"u1\",\"feature\":\"search\",\"timestamp\":1767571200,\"plan\":\"pro\"}\n" +
		"{\"user\":\"u2\",\"event\":\"signup\",\"ts\":\"2026-01-06\"}\n"
	events, _, err = ingest.Parse([]byte(jsonl))
	gate("json lines parse with aliases and epoch", err == nil && len(events) == 2 &&
		events[0].Segment == "pro",
		fmt.Sprintf("events %d err %v", len(events), err))

	bad := "user_id,feature,timestamp\n,search,2026-01-05\nu2,search,not-a-date\n"
	_, _, err = ingest.Parse([]byte(bad))
	refusal, isRefusal := err.(*ingest.Refusal)
	gate("invalid rows refused with every problem", isRefusal && len(refusal.Problems) == 2,
		fmt.Sprintf("err %v", err))

	_, err = ingest.ParseConfig([]byte(`{"churn_inactive_days":0,"power_min_active_days":9999,"bogus":1}`))
	gate("invalid config refused", err != nil, fmt.Sprintf("err %v", err))

	// Determinism and sample sanity.
	first, _ := export.JSON(analyze.Analyze(sample.Events(), 0, sample.Config()))
	second, _ := export.JSON(analyze.Analyze(sample.Events(), 0, sample.Config()))
	gate("sample analysis deterministic", first == second, "two runs compared")
	sr := analyze.Analyze(sample.Events(), 0, sample.Config())
	gate("sample shape sane", sr.Users > 300 && len(sr.Features) == 5 && len(sr.Cohorts) == 8 &&
		len(sr.Segments) == 3 && sr.PowerUsers > 0 && sr.HighRisk > 0,
		fmt.Sprintf("users %d features %d cohorts %d power %d high risk %d",
			sr.Users, len(sr.Features), len(sr.Cohorts), sr.PowerUsers, sr.HighRisk))
	return results
}
