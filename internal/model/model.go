// Package model defines the event, configuration, and report types shared
// by every adoptiongrid package.
package model

import "time"

// Event is one product event. Rows with an empty Feature are lifecycle
// events such as signup or activated. Rows with a Feature set count as
// feature usage.
type Event struct {
	UserID  string    `json:"user_id"`
	Feature string    `json:"feature,omitempty"`
	Name    string    `json:"event"`
	Time    time.Time `json:"timestamp"`
	Segment string    `json:"segment,omitempty"`
}

// Config controls activation, power user, and churn definitions. Zero
// values are replaced by Defaults during validation.
type Config struct {
	// ActivationEvent names the event that marks activation. When empty,
	// activation means the first feature use inside the window.
	ActivationEvent string `json:"activation_event,omitempty"`
	// ActivationWindowDays bounds how long after first sight activation
	// still counts. Default 7.
	ActivationWindowDays int `json:"activation_window_days,omitempty"`
	// PowerMinActiveDays is the distinct active day count that makes a
	// user a power user. Default 8.
	PowerMinActiveDays int `json:"power_min_active_days,omitempty"`
	// ChurnInactiveDays is the inactivity span, measured back from the
	// last event in the data, that marks high churn risk. Default 21.
	ChurnInactiveDays int `json:"churn_inactive_days,omitempty"`
	// MaxCohortWeeks caps cohort grid width. Default 12.
	MaxCohortWeeks int `json:"max_cohort_weeks,omitempty"`
}

// Defaults returns the configuration used when no file is supplied.
func Defaults() Config {
	return Config{
		ActivationWindowDays: 7,
		PowerMinActiveDays:   8,
		ChurnInactiveDays:    21,
		MaxCohortWeeks:       12,
	}
}

// FeatureReport is the adoption summary for one feature.
type FeatureReport struct {
	Feature        string  `json:"feature"`
	Adopters       int     `json:"adopters"`
	AdoptionRate   float64 `json:"adoption_rate"`
	RepeatUsers    int     `json:"repeat_users"`
	RepeatRate     float64 `json:"repeat_rate"`
	PowerUsers     int     `json:"power_users"`
	Events         int     `json:"events"`
	MedianAdoptDay float64 `json:"median_time_to_adopt_days"`
	P90AdoptDay    float64 `json:"p90_time_to_adopt_days"`
	AtRiskAdopters int     `json:"at_risk_adopters"`
}

// CohortRow is one signup week cohort. Cells holds the retained share per
// week offset. A nil cell is immature: its week had not finished when the
// data ends, so it is shown as pending and excluded from weighted curves.
type CohortRow struct {
	WeekStart string     `json:"week_start"`
	Users     int        `json:"users"`
	Cells     []*float64 `json:"cells"`
}

// FunnelStage is one nested activation funnel step.
type FunnelStage struct {
	Stage string  `json:"stage"`
	Users int     `json:"users"`
	Share float64 `json:"share_of_signups"`
}

// SegmentReport splits headline metrics by segment value.
type SegmentReport struct {
	Segment        string             `json:"segment"`
	Users          int                `json:"users"`
	ActivationRate float64            `json:"activation_rate"`
	Week4Retention *float64           `json:"week4_retention,omitempty"`
	FeatureRates   map[string]float64 `json:"feature_adoption_rates"`
	HighRisk       int                `json:"high_churn_risk"`
}

// RiskUser is a churn risk entry. The user id is hashed so exports never
// carry raw identifiers.
type RiskUser struct {
	UserHash     string `json:"user_hash"`
	Segment      string `json:"segment,omitempty"`
	InactiveDays int    `json:"inactive_days"`
	ActiveDays   int    `json:"active_days"`
	FeaturesUsed int    `json:"features_used"`
	WasPowerUser bool   `json:"was_power_user"`
	PrioritySave bool   `json:"priority_save"`
}

// Report is the full analysis result.
type Report struct {
	Users          int             `json:"users"`
	Events         int             `json:"events"`
	FeatureEvents  int             `json:"feature_events"`
	Duplicates     int             `json:"duplicate_events_removed"`
	Features       []FeatureReport `json:"features"`
	ActivationRate float64         `json:"activation_rate"`
	ActivatedUsers int             `json:"activated_users"`
	Funnel         []FunnelStage   `json:"funnel"`
	Cohorts        []CohortRow     `json:"cohorts"`
	RetentionCurve []*float64      `json:"retention_curve"`
	Segments       []SegmentReport `json:"segments"`
	PowerUsers     int             `json:"power_users"`
	PowerShare     float64         `json:"power_event_share"`
	HighRisk       int             `json:"high_churn_risk"`
	MediumRisk     int             `json:"medium_churn_risk"`
	PrioritySaves  []RiskUser      `json:"priority_saves"`
	TopAtRisk      []RiskUser      `json:"top_at_risk"`
	DataStart      string          `json:"data_start"`
	DataEnd        string          `json:"data_end"`
	Warnings       []string        `json:"warnings,omitempty"`
}
