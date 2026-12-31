// Package ingest parses event exports in CSV, JSON array, and JSON lines
// form. Invalid input is refused with every problem listed at once rather
// than silently dropping rows, because a dropped row quietly changes an
// adoption rate.
package ingest

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mekala27-45/adoptiongrid/internal/model"
)

// Refusal carries every problem found in an input.
type Refusal struct {
	Problems []string
}

func (r *Refusal) Error() string {
	return "input refused: " + strings.Join(r.Problems, "; ")
}

var userAliases = []string{"user_id", "user", "userId", "id"}
var featureAliases = []string{"feature", "feature_name"}
var nameAliases = []string{"event", "event_name", "name", "action", "type"}
var timeAliases = []string{"timestamp", "time", "ts", "created_at", "date"}
var segmentAliases = []string{"segment", "plan", "tier", "group"}

// Parse detects the format from the first non-space byte and returns
// deduplicated events sorted by time, plus the duplicate count.
func Parse(data []byte) ([]model.Event, int, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, 0, &Refusal{Problems: []string{"input is empty"}}
	}
	if bytes.ContainsRune(trimmed, 0) {
		return nil, 0, &Refusal{Problems: []string{"input contains binary content"}}
	}
	var (
		events []model.Event
		err    error
	)
	switch trimmed[0] {
	case '[':
		events, err = parseJSONArray(trimmed)
	case '{':
		events, err = parseJSONLines(trimmed)
	default:
		events, err = parseCSV(trimmed)
	}
	if err != nil {
		return nil, 0, err
	}
	if len(events) == 0 {
		return nil, 0, &Refusal{Problems: []string{"input contains no events"}}
	}
	seen := make(map[string]bool, len(events))
	unique := events[:0]
	dupes := 0
	for _, e := range events {
		key := e.UserID + "\x00" + e.Feature + "\x00" + e.Name + "\x00" +
			e.Time.Format(time.RFC3339Nano) + "\x00" + e.Segment
		if seen[key] {
			dupes++
			continue
		}
		seen[key] = true
		unique = append(unique, e)
	}
	sort.Slice(unique, func(i, j int) bool {
		if !unique[i].Time.Equal(unique[j].Time) {
			return unique[i].Time.Before(unique[j].Time)
		}
		if unique[i].UserID != unique[j].UserID {
			return unique[i].UserID < unique[j].UserID
		}
		return unique[i].Name < unique[j].Name
	})
	return unique, dupes, nil
}

func parseCSV(data []byte) ([]model.Event, error) {
	reader := csv.NewReader(bytes.NewReader(data))
	reader.TrimLeadingSpace = true
	records, err := reader.ReadAll()
	if err != nil {
		return nil, &Refusal{Problems: []string{fmt.Sprintf("csv parse failed: %v", err)}}
	}
	if len(records) < 2 {
		return nil, &Refusal{Problems: []string{"csv needs a header row and at least one event row"}}
	}
	header := make(map[string]int)
	for i, name := range records[0] {
		header[strings.TrimSpace(name)] = i
	}
	col := func(aliases []string) int {
		for _, a := range aliases {
			if i, ok := header[a]; ok {
				return i
			}
		}
		return -1
	}
	userCol, featureCol, nameCol, timeCol, segmentCol :=
		col(userAliases), col(featureAliases), col(nameAliases), col(timeAliases), col(segmentAliases)
	var problems []string
	if userCol < 0 {
		problems = append(problems, "csv header is missing a user column (user_id)")
	}
	if timeCol < 0 {
		problems = append(problems, "csv header is missing a timestamp column (timestamp)")
	}
	if featureCol < 0 && nameCol < 0 {
		problems = append(problems, "csv header needs a feature or event column")
	}
	if len(problems) > 0 {
		return nil, &Refusal{Problems: problems}
	}
	get := func(row []string, i int) string {
		if i < 0 || i >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[i])
	}
	var events []model.Event
	for n, row := range records[1:] {
		line := n + 2
		e, problem := buildEvent(get(row, userCol), get(row, featureCol),
			get(row, nameCol), get(row, timeCol), get(row, segmentCol))
		if problem != "" {
			problems = append(problems, fmt.Sprintf("line %d: %s", line, problem))
			continue
		}
		events = append(events, e)
	}
	if len(problems) > 0 {
		return nil, &Refusal{Problems: problems}
	}
	return events, nil
}

type rawEvent map[string]json.RawMessage

func (r rawEvent) str(aliases []string) string {
	for _, a := range aliases {
		raw, ok := r[a]
		if !ok {
			continue
		}
		var s string
		if err := json.Unmarshal(raw, &s); err == nil {
			return strings.TrimSpace(s)
		}
		var num float64
		if err := json.Unmarshal(raw, &num); err == nil {
			return strconv.FormatFloat(num, 'f', -1, 64)
		}
	}
	return ""
}

func parseJSONArray(data []byte) ([]model.Event, error) {
	var rows []rawEvent
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&rows); err != nil {
		return nil, &Refusal{Problems: []string{fmt.Sprintf("json parse failed: %v", err)}}
	}
	var events []model.Event
	var problems []string
	for i, row := range rows {
		e, problem := buildEvent(row.str(userAliases), row.str(featureAliases),
			row.str(nameAliases), row.str(timeAliases), row.str(segmentAliases))
		if problem != "" {
			problems = append(problems, fmt.Sprintf("item %d: %s", i+1, problem))
			continue
		}
		events = append(events, e)
	}
	if len(problems) > 0 {
		return nil, &Refusal{Problems: problems}
	}
	return events, nil
}

func parseJSONLines(data []byte) ([]model.Event, error) {
	var events []model.Event
	var problems []string
	for n, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var row rawEvent
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			problems = append(problems, fmt.Sprintf("line %d: invalid json object", n+1))
			continue
		}
		e, problem := buildEvent(row.str(userAliases), row.str(featureAliases),
			row.str(nameAliases), row.str(timeAliases), row.str(segmentAliases))
		if problem != "" {
			problems = append(problems, fmt.Sprintf("line %d: %s", n+1, problem))
			continue
		}
		events = append(events, e)
	}
	if len(problems) > 0 {
		return nil, &Refusal{Problems: problems}
	}
	return events, nil
}

func buildEvent(user, feature, name, stamp, segment string) (model.Event, string) {
	if user == "" {
		return model.Event{}, "missing user_id"
	}
	if feature == "" && name == "" {
		return model.Event{}, "missing both feature and event"
	}
	if name == "" {
		name = "used"
	}
	t, err := parseTime(stamp)
	if err != nil {
		return model.Event{}, fmt.Sprintf("unparseable timestamp %q", stamp)
	}
	return model.Event{
		UserID:  user,
		Feature: strings.ToLower(feature),
		Name:    strings.ToLower(name),
		Time:    t.UTC(),
		Segment: strings.ToLower(segment),
	}, ""
}

var timeLayouts = []string{
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02 15:04:05",
	"2006-01-02T15:04:05",
	"2006-01-02",
}

func parseTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, fmt.Errorf("empty timestamp")
	}
	for _, layout := range timeLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	// Epoch seconds or milliseconds.
	if secs, err := strconv.ParseInt(s, 10, 64); err == nil {
		if secs > 1_000_000_000_000 {
			return time.UnixMilli(secs), nil
		}
		return time.Unix(secs, 0), nil
	}
	return time.Time{}, fmt.Errorf("unknown timestamp format")
}

// ParseConfig reads a JSON config file, applies defaults for zero fields,
// and refuses invalid values with every problem listed.
func ParseConfig(data []byte) (model.Config, error) {
	cfg := model.Defaults()
	if len(bytes.TrimSpace(data)) == 0 {
		return cfg, nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var raw model.Config
	if err := dec.Decode(&raw); err != nil {
		return cfg, &Refusal{Problems: []string{fmt.Sprintf("config parse failed: %v", err)}}
	}
	var problems []string
	check := func(name string, value, min, max int) {
		if value != 0 && (value < min || value > max) {
			problems = append(problems,
				fmt.Sprintf("%s must be between %d and %d, got %d", name, min, max, value))
		}
	}
	check("activation_window_days", raw.ActivationWindowDays, 0, 365)
	check("power_min_active_days", raw.PowerMinActiveDays, 1, 365)
	check("churn_inactive_days", raw.ChurnInactiveDays, 1, 365)
	check("max_cohort_weeks", raw.MaxCohortWeeks, 1, 52)
	if len(problems) > 0 {
		return cfg, &Refusal{Problems: problems}
	}
	cfg.ActivationEvent = strings.ToLower(strings.TrimSpace(raw.ActivationEvent))
	if raw.ActivationWindowDays != 0 {
		cfg.ActivationWindowDays = raw.ActivationWindowDays
	}
	if raw.PowerMinActiveDays != 0 {
		cfg.PowerMinActiveDays = raw.PowerMinActiveDays
	}
	if raw.ChurnInactiveDays != 0 {
		cfg.ChurnInactiveDays = raw.ChurnInactiveDays
	}
	if raw.MaxCohortWeeks != 0 {
		cfg.MaxCohortWeeks = raw.MaxCohortWeeks
	}
	return cfg, nil
}
