package ingest

import "testing"

func TestParseCSV(t *testing.T) {
	data := "user_id,feature,event,timestamp,segment\n" +
		"u1,Search,used,2026-01-05 10:00:00,Pro\n" +
		"u1,,signup,2026-01-05,pro\n"
	events, dupes, err := Parse([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || dupes != 0 {
		t.Fatalf("events %d dupes %d", len(events), dupes)
	}
	if events[0].Name != "signup" || events[1].Feature != "search" || events[1].Segment != "pro" {
		t.Fatalf("normalisation wrong: %+v", events)
	}
}

func TestParseJSONArray(t *testing.T) {
	data := `[{"user_id":"u1","feature":"exports","timestamp":"2026-01-05T10:00:00Z"},
	          {"user_id":"u2","event":"signup","timestamp":"2026-01-06"}]`
	events, _, err := Parse([]byte(data))
	if err != nil || len(events) != 2 {
		t.Fatalf("events %d err %v", len(events), err)
	}
	if events[0].Name != "used" {
		t.Fatalf("default event name missing: %+v", events[0])
	}
}

func TestRefusals(t *testing.T) {
	cases := map[string]string{
		"empty":        "",
		"binary":       "a\x00b",
		"no user col":  "feature,timestamp\nsearch,2026-01-05\n",
		"bad jsonl":    "{not json}\n",
		"header only":  "user_id,feature,timestamp\n",
		"missing both": "user_id,timestamp\nu1,2026-01-05\n",
	}
	for name, data := range cases {
		if _, _, err := Parse([]byte(data)); err == nil {
			t.Errorf("%s: expected refusal", name)
		}
	}
}

func TestParseConfig(t *testing.T) {
	cfg, err := ParseConfig([]byte(`{"activation_event":"Activated","churn_inactive_days":14}`))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ActivationEvent != "activated" || cfg.ChurnInactiveDays != 14 || cfg.PowerMinActiveDays != 8 {
		t.Fatalf("config wrong: %+v", cfg)
	}
	if _, err := ParseConfig([]byte(`{"max_cohort_weeks":99}`)); err == nil {
		t.Fatal("expected refusal for out of range weeks")
	}
}
