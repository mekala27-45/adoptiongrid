// Package export renders a report as text, Markdown, escaped HTML, or
// JSON. User identifiers only ever appear hashed.
package export

import (
	"encoding/json"
	"fmt"
	"html"
	"sort"
	"strings"

	"github.com/mekala27-45/adoptiongrid/internal/model"
)

func pct(v float64) string { return fmt.Sprintf("%.1f%%", v*100) }

func cell(v *float64) string {
	if v == nil {
		return "pending"
	}
	return pct(*v)
}

// Text is the compact terminal summary.
func Text(r model.Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "adoptiongrid report %s to %s\n", r.DataStart, r.DataEnd)
	fmt.Fprintf(&b, "users %d  events %d  feature events %d  duplicates removed %d\n",
		r.Users, r.Events, r.FeatureEvents, r.Duplicates)
	fmt.Fprintf(&b, "activation %s (%d users)\n", pct(r.ActivationRate), r.ActivatedUsers)
	b.WriteString("\nfeatures by adoption\n")
	for _, f := range r.Features {
		fmt.Fprintf(&b, "  %-14s adopt %s (%d)  repeat %s  median adopt %.1fd  p90 %.1fd  power %d  at risk %d\n",
			f.Feature, pct(f.AdoptionRate), f.Adopters, pct(f.RepeatRate),
			f.MedianAdoptDay, f.P90AdoptDay, f.PowerUsers, f.AtRiskAdopters)
	}
	b.WriteString("\nfunnel\n")
	for _, s := range r.Funnel {
		fmt.Fprintf(&b, "  %-20s %d  %s\n", s.Stage, s.Users, pct(s.Share))
	}
	b.WriteString("\nretention curve (weighted, mature cells only)\n  ")
	for i, v := range r.RetentionCurve {
		fmt.Fprintf(&b, "w%d %s  ", i, cell(v))
	}
	b.WriteString("\n\ncohort grid\n")
	for _, row := range r.Cohorts {
		fmt.Fprintf(&b, "  %s  n=%-4d ", row.WeekStart, row.Users)
		for _, c := range row.Cells {
			fmt.Fprintf(&b, "%8s", cell(c))
		}
		b.WriteString("\n")
	}
	if len(r.Segments) > 0 {
		b.WriteString("\nsegments\n")
		for _, s := range r.Segments {
			week4 := "pending"
			if s.Week4Retention != nil {
				week4 = pct(*s.Week4Retention)
			}
			fmt.Fprintf(&b, "  %-10s users %-4d activation %s  week4 retention %s  high risk %d\n",
				s.Segment, s.Users, pct(s.ActivationRate), week4, s.HighRisk)
		}
	}
	fmt.Fprintf(&b, "\npower users %d driving %s of feature events\n", r.PowerUsers, pct(r.PowerShare))
	fmt.Fprintf(&b, "churn risk high %d  medium %d  priority saves %d\n",
		r.HighRisk, r.MediumRisk, len(r.PrioritySaves))
	for _, w := range r.Warnings {
		fmt.Fprintf(&b, "warning: %s\n", w)
	}
	return b.String()
}

// Markdown renders the full report for sharing in a doc or pull request.
func Markdown(r model.Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Feature adoption report\n\nData %s to %s. %d users, %d events (%d feature events, %d duplicates removed).\n\n",
		r.DataStart, r.DataEnd, r.Users, r.Events, r.FeatureEvents, r.Duplicates)
	fmt.Fprintf(&b, "Activation rate **%s** (%d of %d users).\n\n", pct(r.ActivationRate), r.ActivatedUsers, r.Users)
	b.WriteString("## Feature adoption\n\n| Feature | Adoption | Adopters | Repeat rate | Median days to adopt | P90 days | Power users | At-risk adopters |\n| --- | --- | --- | --- | --- | --- | --- | --- |\n")
	for _, f := range r.Features {
		fmt.Fprintf(&b, "| %s | %s | %d | %s | %.1f | %.1f | %d | %d |\n",
			f.Feature, pct(f.AdoptionRate), f.Adopters, pct(f.RepeatRate),
			f.MedianAdoptDay, f.P90AdoptDay, f.PowerUsers, f.AtRiskAdopters)
	}
	b.WriteString("\n## Activation funnel\n\n| Stage | Users | Share of signups |\n| --- | --- | --- |\n")
	for _, s := range r.Funnel {
		fmt.Fprintf(&b, "| %s | %d | %s |\n", s.Stage, s.Users, pct(s.Share))
	}
	b.WriteString("\n## Cohort retention\n\nPending cells had not finished when the data ends and are excluded from the weighted curve.\n\n")
	maxCells := 0
	for _, row := range r.Cohorts {
		if len(row.Cells) > maxCells {
			maxCells = len(row.Cells)
		}
	}
	b.WriteString("| Cohort week | Users |")
	for i := 0; i < maxCells; i++ {
		fmt.Fprintf(&b, " W%d |", i)
	}
	b.WriteString("\n| --- | --- |")
	for i := 0; i < maxCells; i++ {
		b.WriteString(" --- |")
	}
	b.WriteString("\n")
	for _, row := range r.Cohorts {
		fmt.Fprintf(&b, "| %s | %d |", row.WeekStart, row.Users)
		for i := 0; i < maxCells; i++ {
			if i < len(row.Cells) {
				fmt.Fprintf(&b, " %s |", cell(row.Cells[i]))
			} else {
				b.WriteString(" |")
			}
		}
		b.WriteString("\n")
	}
	b.WriteString("| **Weighted** | |")
	for i := 0; i < maxCells; i++ {
		if i < len(r.RetentionCurve) {
			fmt.Fprintf(&b, " **%s** |", cell(r.RetentionCurve[i]))
		} else {
			b.WriteString(" |")
		}
	}
	b.WriteString("\n")
	if len(r.Segments) > 0 {
		b.WriteString("\n## Segments\n\n| Segment | Users | Activation | Week 4 retention | High churn risk |\n| --- | --- | --- | --- | --- |\n")
		for _, s := range r.Segments {
			week4 := "pending"
			if s.Week4Retention != nil {
				week4 = pct(*s.Week4Retention)
			}
			fmt.Fprintf(&b, "| %s | %d | %s | %s | %d |\n",
				s.Segment, s.Users, pct(s.ActivationRate), week4, s.HighRisk)
		}
	}
	fmt.Fprintf(&b, "\n## Power users and churn risk\n\n%d power users drive %s of feature events. %d users are high churn risk, %d medium, %d priority saves (former power users now inactive).\n",
		r.PowerUsers, pct(r.PowerShare), r.HighRisk, r.MediumRisk, len(r.PrioritySaves))
	if len(r.TopAtRisk) > 0 {
		b.WriteString("\n| User (hashed) | Segment | Inactive days | Active days | Features used | Priority save |\n| --- | --- | --- | --- | --- | --- |\n")
		for _, u := range r.TopAtRisk {
			fmt.Fprintf(&b, "| %s | %s | %d | %d | %d | %v |\n",
				u.UserHash, u.Segment, u.InactiveDays, u.ActiveDays, u.FeaturesUsed, u.PrioritySave)
		}
	}
	for _, w := range r.Warnings {
		fmt.Fprintf(&b, "\nWarning: %s.\n", w)
	}
	return b.String()
}

// HTML renders a standalone escaped report page with no scripts.
func HTML(r model.Report) string {
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	b.WriteString("<title>Feature adoption report</title>\n<style>")
	b.WriteString("body{font-family:system-ui,sans-serif;margin:2rem auto;max-width:60rem;padding:0 1rem;color:#14202e}" +
		"table{border-collapse:collapse;margin:1rem 0}th,td{border:1px solid #c9d4e0;padding:.4rem .6rem;text-align:right}" +
		"th:first-child,td:first-child{text-align:left}h1{font-size:1.6rem}")
	b.WriteString("</style>\n</head>\n<body>\n<h1>Feature adoption report</h1>\n")
	fmt.Fprintf(&b, "<p>Data %s to %s. %d users, %d events. Activation rate %s.</p>\n",
		html.EscapeString(r.DataStart), html.EscapeString(r.DataEnd), r.Users, r.Events, pct(r.ActivationRate))
	b.WriteString("<h2>Feature adoption</h2>\n<table><tr><th>Feature</th><th>Adoption</th><th>Adopters</th><th>Repeat rate</th><th>Median days to adopt</th></tr>\n")
	for _, f := range r.Features {
		fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td><td>%d</td><td>%s</td><td>%.1f</td></tr>\n",
			html.EscapeString(f.Feature), pct(f.AdoptionRate), f.Adopters, pct(f.RepeatRate), f.MedianAdoptDay)
	}
	b.WriteString("</table>\n<h2>Cohort retention</h2>\n<table><tr><th>Cohort week</th><th>Users</th>")
	maxCells := 0
	for _, row := range r.Cohorts {
		if len(row.Cells) > maxCells {
			maxCells = len(row.Cells)
		}
	}
	for i := 0; i < maxCells; i++ {
		fmt.Fprintf(&b, "<th>W%d</th>", i)
	}
	b.WriteString("</tr>\n")
	for _, row := range r.Cohorts {
		fmt.Fprintf(&b, "<tr><td>%s</td><td>%d</td>", html.EscapeString(row.WeekStart), row.Users)
		for i := 0; i < maxCells; i++ {
			if i < len(row.Cells) {
				fmt.Fprintf(&b, "<td>%s</td>", cell(row.Cells[i]))
			} else {
				b.WriteString("<td></td>")
			}
		}
		b.WriteString("</tr>\n")
	}
	b.WriteString("</table>\n")
	if len(r.Segments) > 0 {
		names := make([]string, 0, len(r.Segments))
		for _, s := range r.Segments {
			names = append(names, s.Segment)
		}
		sort.Strings(names)
		b.WriteString("<h2>Segments</h2>\n<table><tr><th>Segment</th><th>Users</th><th>Activation</th><th>High churn risk</th></tr>\n")
		for _, s := range r.Segments {
			fmt.Fprintf(&b, "<tr><td>%s</td><td>%d</td><td>%s</td><td>%d</td></tr>\n",
				html.EscapeString(s.Segment), s.Users, pct(s.ActivationRate), s.HighRisk)
		}
		b.WriteString("</table>\n")
	}
	fmt.Fprintf(&b, "<p>%d power users drive %s of feature events. %d users are high churn risk, %d medium.</p>\n",
		r.PowerUsers, pct(r.PowerShare), r.HighRisk, r.MediumRisk)
	for _, w := range r.Warnings {
		fmt.Fprintf(&b, "<p>Warning: %s.</p>\n", html.EscapeString(w))
	}
	b.WriteString("</body>\n</html>\n")
	return b.String()
}

// JSON renders the report as indented JSON.
func JSON(r model.Report) (string, error) {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data) + "\n", nil
}
