// Package analyze computes feature adoption, activation, cohort
// retention, segment splits, power users, and churn risk from parsed
// events. Everything is deterministic: the same events and config always
// produce the same report, byte for byte after export.
package analyze

import (
	"crypto/sha256"
	"encoding/hex"
	"math"
	"sort"
	"time"

	"github.com/mekala27-45/adoptiongrid/internal/model"
)

type userState struct {
	id           string
	firstSeen    time.Time
	lastSeen     time.Time
	segment      string
	segmentVotes map[string]int
	activeDays   map[string]bool // feature-use days, YYYY-MM-DD
	featureDays  map[string]map[string]bool
	featureFirst map[string]time.Time
	featureCount map[string]int
	activatedAt  *time.Time
	cohortWeek   time.Time
	weekActive   map[int]bool // cohort week offset with feature use
}

// Analyze runs the full report over deduplicated events.
func Analyze(events []model.Event, duplicates int, cfg model.Config) model.Report {
	users := map[string]*userState{}
	featureEvents := 0
	var dataStart, dataEnd time.Time
	for i, e := range events {
		if i == 0 || e.Time.Before(dataStart) {
			dataStart = e.Time
		}
		if i == 0 || e.Time.After(dataEnd) {
			dataEnd = e.Time
		}
		u := users[e.UserID]
		if u == nil {
			u = &userState{
				id:           e.UserID,
				firstSeen:    e.Time,
				lastSeen:     e.Time,
				segmentVotes: map[string]int{},
				activeDays:   map[string]bool{},
				featureDays:  map[string]map[string]bool{},
				featureFirst: map[string]time.Time{},
				featureCount: map[string]int{},
				weekActive:   map[int]bool{},
			}
			users[e.UserID] = u
		}
		if e.Time.Before(u.firstSeen) {
			u.firstSeen = e.Time
		}
		if e.Time.After(u.lastSeen) {
			u.lastSeen = e.Time
		}
		if e.Segment != "" {
			u.segmentVotes[e.Segment]++
		}
		if e.Feature != "" {
			featureEvents++
			day := e.Time.Format("2006-01-02")
			u.activeDays[day] = true
			if u.featureDays[e.Feature] == nil {
				u.featureDays[e.Feature] = map[string]bool{}
			}
			u.featureDays[e.Feature][day] = true
			if first, ok := u.featureFirst[e.Feature]; !ok || e.Time.Before(first) {
				u.featureFirst[e.Feature] = e.Time
			}
			u.featureCount[e.Feature]++
		}
	}
	// Second pass: cohort weeks and activation need firstSeen settled.
	activationSeen := false
	for _, e := range events {
		u := users[e.UserID]
		if e.Feature != "" {
			offset := weekOffset(u.cohortWeekOrSet(), e.Time)
			if offset >= 0 {
				u.weekActive[offset] = true
			}
		}
		isActivation := false
		if cfg.ActivationEvent != "" {
			isActivation = e.Name == cfg.ActivationEvent
			if isActivation {
				activationSeen = true
			}
		} else {
			isActivation = e.Feature != ""
		}
		if isActivation {
			deadline := u.firstSeen.AddDate(0, 0, cfg.ActivationWindowDays)
			if !e.Time.After(deadline) && (u.activatedAt == nil || e.Time.Before(*u.activatedAt)) {
				t := e.Time
				u.activatedAt = &t
			}
		}
	}
	for _, u := range users {
		u.segment = pickSegment(u.segmentVotes)
		u.cohortWeekOrSet()
	}

	report := model.Report{
		Users:         len(users),
		Events:        len(events),
		FeatureEvents: featureEvents,
		Duplicates:    duplicates,
		DataStart:     dataStart.Format("2006-01-02"),
		DataEnd:       dataEnd.Format("2006-01-02"),
	}
	if len(users) < 30 {
		report.Warnings = append(report.Warnings,
			"small sample: fewer than 30 users, treat rates as directional")
	}
	if cfg.ActivationEvent != "" && !activationSeen {
		report.Warnings = append(report.Warnings,
			"configured activation event never appears in the data")
	}

	report.Features = featureReports(users, cfg, dataEnd)
	activated, repeat, power := 0, 0, 0
	for _, u := range users {
		if u.activatedAt != nil {
			activated++
			if len(u.activeDays) >= 2 {
				repeat++
			}
			if len(u.activeDays) >= cfg.PowerMinActiveDays {
				power++
			}
		}
	}
	report.ActivatedUsers = activated
	report.ActivationRate = share(activated, len(users))
	report.Funnel = []model.FunnelStage{
		{Stage: "signed up", Users: len(users), Share: 1},
		{Stage: "activated", Users: activated, Share: share(activated, len(users))},
		{Stage: "repeat feature use", Users: repeat, Share: share(repeat, len(users))},
		{Stage: "power user", Users: power, Share: share(power, len(users))},
	}
	report.Cohorts, report.RetentionCurve = cohortGrid(users, cfg, dataEnd)
	if len(report.Cohorts) == 1 {
		report.Warnings = append(report.Warnings,
			"single signup cohort: retention curve reflects one week of users")
	}
	report.Segments = segmentReports(users, report.Features, cfg, dataEnd)
	if len(report.Segments) == 0 {
		report.Warnings = append(report.Warnings, "no segment values in the data")
	}
	fillPowerAndRisk(&report, users, cfg, dataEnd)
	return report
}

func (u *userState) cohortWeekOrSet() time.Time {
	if u.cohortWeek.IsZero() {
		u.cohortWeek = mondayOf(u.firstSeen)
	}
	return u.cohortWeek
}

func mondayOf(t time.Time) time.Time {
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	// Go Weekday: Sunday is 0. Shift so Monday starts the week.
	shift := (int(d.Weekday()) + 6) % 7
	return d.AddDate(0, 0, -shift)
}

func weekOffset(cohortWeek, t time.Time) int {
	days := int(mondayOf(t).Sub(cohortWeek).Hours() / 24)
	return days / 7
}

func pickSegment(votes map[string]int) string {
	best, bestCount := "", 0
	for segment, count := range votes {
		if count > bestCount || (count == bestCount && segment < best) {
			best, bestCount = segment, count
		}
	}
	return best
}

func share(part, whole int) float64 {
	if whole == 0 {
		return 0
	}
	return float64(part) / float64(whole)
}

func inactiveDays(u *userState, dataEnd time.Time) int {
	end := time.Date(dataEnd.Year(), dataEnd.Month(), dataEnd.Day(), 0, 0, 0, 0, time.UTC)
	last := time.Date(u.lastSeen.Year(), u.lastSeen.Month(), u.lastSeen.Day(), 0, 0, 0, 0, time.UTC)
	return int(end.Sub(last).Hours() / 24)
}

func featureReports(users map[string]*userState, cfg model.Config, dataEnd time.Time) []model.FeatureReport {
	names := map[string]bool{}
	for _, u := range users {
		for feature := range u.featureFirst {
			names[feature] = true
		}
	}
	sorted := make([]string, 0, len(names))
	for name := range names {
		sorted = append(sorted, name)
	}
	sort.Strings(sorted)
	reports := make([]model.FeatureReport, 0, len(sorted))
	for _, feature := range sorted {
		fr := model.FeatureReport{Feature: feature}
		var adoptDays []float64
		for _, u := range users {
			first, ok := u.featureFirst[feature]
			if !ok {
				continue
			}
			fr.Adopters++
			fr.Events += u.featureCount[feature]
			adoptDays = append(adoptDays, first.Sub(u.firstSeen).Hours()/24)
			if len(u.featureDays[feature]) >= 2 {
				fr.RepeatUsers++
			}
			if len(u.featureDays[feature]) >= cfg.PowerMinActiveDays {
				fr.PowerUsers++
			}
			if inactiveDays(u, dataEnd) >= cfg.ChurnInactiveDays {
				fr.AtRiskAdopters++
			}
		}
		fr.AdoptionRate = share(fr.Adopters, len(users))
		fr.RepeatRate = share(fr.RepeatUsers, fr.Adopters)
		fr.MedianAdoptDay = median(adoptDays)
		fr.P90AdoptDay = percentile(adoptDays, 0.90)
		reports = append(reports, fr)
	}
	sort.Slice(reports, func(i, j int) bool {
		if reports[i].AdoptionRate != reports[j].AdoptionRate {
			return reports[i].AdoptionRate > reports[j].AdoptionRate
		}
		return reports[i].Feature < reports[j].Feature
	})
	return reports
}

func median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}
	return (sorted[mid-1] + sorted[mid]) / 2
}

// percentile uses the nearest-rank method so the result is always an
// observed value, which keeps small samples honest.
func percentile(values []float64, p float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	rank := int(math.Ceil(p * float64(len(sorted))))
	if rank < 1 {
		rank = 1
	}
	if rank > len(sorted) {
		rank = len(sorted)
	}
	return sorted[rank-1]
}

func cohortGrid(users map[string]*userState, cfg model.Config, dataEnd time.Time) ([]model.CohortRow, []*float64) {
	byWeek := map[time.Time][]*userState{}
	var weeks []time.Time
	for _, u := range users {
		if _, ok := byWeek[u.cohortWeek]; !ok {
			weeks = append(weeks, u.cohortWeek)
		}
		byWeek[u.cohortWeek] = append(byWeek[u.cohortWeek], u)
	}
	sort.Slice(weeks, func(i, j int) bool { return weeks[i].Before(weeks[j]) })
	endDate := time.Date(dataEnd.Year(), dataEnd.Month(), dataEnd.Day(), 0, 0, 0, 0, time.UTC)
	rows := make([]model.CohortRow, 0, len(weeks))
	retainedByOffset := map[int]int{}
	usersByOffset := map[int]int{}
	maxOffset := -1
	for _, week := range weeks {
		members := byWeek[week]
		width := weekOffset(week, dataEnd) + 1
		if width > cfg.MaxCohortWeeks {
			width = cfg.MaxCohortWeeks
		}
		row := model.CohortRow{WeekStart: week.Format("2006-01-02"), Users: len(members)}
		for offset := 0; offset < width; offset++ {
			weekEnd := week.AddDate(0, 0, offset*7+6)
			if weekEnd.After(endDate) {
				row.Cells = append(row.Cells, nil) // immature, censored
				continue
			}
			retained := 0
			for _, u := range members {
				if u.weekActive[offset] {
					retained++
				}
			}
			value := share(retained, len(members))
			row.Cells = append(row.Cells, &value)
			retainedByOffset[offset] += retained
			usersByOffset[offset] += len(members)
			if offset > maxOffset {
				maxOffset = offset
			}
		}
		rows = append(rows, row)
	}
	curve := make([]*float64, maxOffset+1)
	for offset := 0; offset <= maxOffset; offset++ {
		if usersByOffset[offset] > 0 {
			value := share(retainedByOffset[offset], usersByOffset[offset])
			curve[offset] = &value
		}
	}
	return rows, curve
}

func segmentReports(users map[string]*userState, features []model.FeatureReport, cfg model.Config, dataEnd time.Time) []model.SegmentReport {
	bySegment := map[string][]*userState{}
	for _, u := range users {
		if u.segment != "" {
			bySegment[u.segment] = append(bySegment[u.segment], u)
		}
	}
	names := make([]string, 0, len(bySegment))
	for name := range bySegment {
		names = append(names, name)
	}
	sort.Strings(names)
	endDate := time.Date(dataEnd.Year(), dataEnd.Month(), dataEnd.Day(), 0, 0, 0, 0, time.UTC)
	reports := make([]model.SegmentReport, 0, len(names))
	for _, name := range names {
		members := bySegment[name]
		sr := model.SegmentReport{
			Segment:      name,
			Users:        len(members),
			FeatureRates: map[string]float64{},
		}
		activated := 0
		mature4, retained4 := 0, 0
		for _, u := range members {
			if u.activatedAt != nil {
				activated++
			}
			if inactiveDays(u, dataEnd) >= cfg.ChurnInactiveDays {
				sr.HighRisk++
			}
			if !u.cohortWeek.AddDate(0, 0, 4*7+6).After(endDate) {
				mature4++
				if u.weekActive[4] {
					retained4++
				}
			}
		}
		sr.ActivationRate = share(activated, len(members))
		if mature4 > 0 {
			value := share(retained4, mature4)
			sr.Week4Retention = &value
		}
		for _, fr := range features {
			adopters := 0
			for _, u := range members {
				if _, ok := u.featureFirst[fr.Feature]; ok {
					adopters++
				}
			}
			sr.FeatureRates[fr.Feature] = share(adopters, len(members))
		}
		reports = append(reports, sr)
	}
	return reports
}

func hashUser(id string) string {
	sum := sha256.Sum256([]byte(id))
	return "u_" + hex.EncodeToString(sum[:])[:10]
}

func fillPowerAndRisk(report *model.Report, users map[string]*userState, cfg model.Config, dataEnd time.Time) {
	mediumFloor := int(math.Ceil(float64(cfg.ChurnInactiveDays) * 2 / 3))
	powerEvents := 0
	var atRisk []model.RiskUser
	for _, u := range users {
		isPower := len(u.activeDays) >= cfg.PowerMinActiveDays
		if isPower {
			report.PowerUsers++
			for _, count := range u.featureCount {
				powerEvents += count
			}
		}
		inactive := inactiveDays(u, dataEnd)
		if inactive >= cfg.ChurnInactiveDays {
			report.HighRisk++
		} else if inactive >= mediumFloor {
			report.MediumRisk++
		} else {
			continue
		}
		entry := model.RiskUser{
			UserHash:     hashUser(u.id),
			Segment:      u.segment,
			InactiveDays: inactive,
			ActiveDays:   len(u.activeDays),
			FeaturesUsed: len(u.featureFirst),
			WasPowerUser: isPower,
			PrioritySave: isPower && inactive >= cfg.ChurnInactiveDays,
		}
		atRisk = append(atRisk, entry)
		if entry.PrioritySave {
			report.PrioritySaves = append(report.PrioritySaves, entry)
		}
	}
	report.PowerShare = share(powerEvents, report.FeatureEvents)
	sortRisk := func(list []model.RiskUser) {
		sort.Slice(list, func(i, j int) bool {
			if list[i].InactiveDays != list[j].InactiveDays {
				return list[i].InactiveDays > list[j].InactiveDays
			}
			if list[i].ActiveDays != list[j].ActiveDays {
				return list[i].ActiveDays > list[j].ActiveDays
			}
			return list[i].UserHash < list[j].UserHash
		})
	}
	sortRisk(atRisk)
	sortRisk(report.PrioritySaves)
	if len(atRisk) > 10 {
		atRisk = atRisk[:10]
	}
	if len(report.PrioritySaves) > 10 {
		report.PrioritySaves = report.PrioritySaves[:10]
	}
	report.TopAtRisk = atRisk
	if report.TopAtRisk == nil {
		report.TopAtRisk = []model.RiskUser{}
	}
	if report.PrioritySaves == nil {
		report.PrioritySaves = []model.RiskUser{}
	}
}
