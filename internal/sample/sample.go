// Package sample builds the deterministic demo dataset: eight weekly
// signup cohorts across three plans and five features, with segment
// dependent adoption and decaying retention. A small linear congruential
// generator keeps the data identical on every machine and Go version.
package sample

import (
	"fmt"
	"time"

	"github.com/mekala27-45/adoptiongrid/internal/model"
)

type rng struct{ state uint64 }

func (r *rng) next() float64 {
	r.state = r.state*6364136223846793005 + 1442695040888963407
	return float64(r.state>>11) / float64(1<<53)
}

func (r *rng) intn(n int) int { return int(r.next() * float64(n)) }

var features = []string{"search", "dashboards", "exports", "automations", "integrations"}

// adoption probability per segment, indexed like features.
var adoption = map[string][]float64{
	"free": {0.82, 0.44, 0.18, 0.07, 0.05},
	"pro":  {0.93, 0.78, 0.55, 0.34, 0.22},
	"team": {0.96, 0.88, 0.71, 0.58, 0.47},
}

var activationProb = map[string]float64{"free": 0.52, "pro": 0.79, "team": 0.9}
var weeklyKeep = map[string]float64{"free": 0.72, "pro": 0.86, "team": 0.92}

// Events returns the demo event stream, unsorted.
func Events() []model.Event {
	r := &rng{state: 20261222}
	start := time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC) // a Monday
	var events []model.Event
	userSeq := 0
	for cohort := 0; cohort < 8; cohort++ {
		cohortUsers := 48 + r.intn(18)
		for i := 0; i < cohortUsers; i++ {
			userSeq++
			user := fmt.Sprintf("user-%04d", userSeq)
			roll := r.next()
			segment := "free"
			switch {
			case roll > 0.86:
				segment = "team"
			case roll > 0.55:
				segment = "pro"
			}
			signupDay := cohort*7 + r.intn(7)
			signup := start.AddDate(0, 0, signupDay).Add(time.Duration(r.intn(600)) * time.Minute)
			events = append(events, model.Event{
				UserID: user, Name: "signup", Time: signup, Segment: segment,
			})
			activated := r.next() < activationProb[segment]
			if activated {
				delay := r.intn(3)
				if r.next() < 0.12 {
					delay = 8 + r.intn(6) // late activation, outside a 7 day window
				}
				events = append(events, model.Event{
					UserID: user, Name: "activated", Segment: segment,
					Time: signup.AddDate(0, 0, delay).Add(time.Hour),
				})
			}
			// Which features this user ever adopts, and from which week.
			adoptWeek := map[string]int{}
			for fi, feature := range features {
				p := adoption[segment][fi]
				if !activated {
					p *= 0.35
				}
				if r.next() < p {
					adoptWeek[feature] = cohort + r.intn(3)
				}
			}
			if len(adoptWeek) == 0 {
				continue
			}
			// Weekly activity with decay. A slice of early power users
			// stops abruptly so churn risk has something to find.
			abruptStop := cohort <= 2 && segment != "free" && r.next() < 0.10
			alive := true
			for week := cohort; week <= 11 && alive; week++ {
				if week > cohort && r.next() > weeklyKeep[segment] {
					if r.next() < 0.55 {
						alive = false
						break
					}
					continue // skipped week, may return
				}
				if abruptStop && week == cohort+5 {
					alive = false
					break
				}
				for _, feature := range features {
					fromWeek, adopted := adoptWeek[feature]
					if !adopted || week < fromWeek {
						continue
					}
					uses := 1 + r.intn(3)
					if segment == "team" {
						uses++
					}
					for k := 0; k < uses; k++ {
						day := week*7 + r.intn(7)
						if day < signupDay {
							day = signupDay
						}
						events = append(events, model.Event{
							UserID: user, Feature: feature, Name: "used", Segment: segment,
							Time: start.AddDate(0, 0, day).Add(time.Duration(r.intn(720)) * time.Minute),
						})
					}
				}
			}
		}
	}
	return events
}

// Config returns the demo configuration.
func Config() model.Config {
	cfg := model.Defaults()
	cfg.ActivationEvent = "activated"
	return cfg
}
