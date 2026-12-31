# adoptiongrid

Feature adoption analytics in Go: adoption rates, activation funnel,
cohort retention grid, segment splits, power users, and churn risk from
one product event export. Standard library only, no network calls, no
keys.

Live demo: https://mekala27-45.github.io/adoptiongrid/

Adoption questions usually die in a dashboard screenshot. The cohort
grid mixes immature weeks into the retention curve, the activation
definition lives in one analyst head, and the at-risk list carries raw
user ids into a shared doc. adoptiongrid reads a CSV, JSON array, or
JSON lines event export, applies explicit definitions from a small
config file, censors cohort weeks that had not finished when the data
ends, and exports a report that hashes every user id it names.

## What it computes

- Feature adoption per feature: adopters, adoption rate over all users,
  repeat rate (use on two or more distinct days), power users per
  feature, median and p90 time to adopt in days from first sight, and
  adopters who are now high churn risk. Features rank by adoption rate.
- Activation with a named event and a window, for example an
  `activated` event within 7 days of first sight. With no activation
  event configured, activation means first feature use inside the
  window. A configured event that never appears raises a warning
  instead of silently reporting zero.
- A nested funnel: signed up, activated, repeat feature use, power
  user. Every stage is a subset of the one above it, so the drop-off
  reading is honest.
- Weekly signup cohorts (Monday start) with a retention grid. A cell
  whose week had not finished when the data ends is marked pending and
  excluded from the weighted retention curve, so young cohorts never
  drag the curve down with half a week of data.
- Segment splits by plan or tier: users, activation rate, week 4
  retention over mature users only, per-feature adoption rates, and
  high churn risk counts. A user segment is the most frequent segment
  value on their events.
- Power users by distinct active days, with their share of all feature
  events. Churn risk tiers from inactivity measured back from the last
  event in the data, plus priority saves: former power users who have
  gone quiet. Named users appear only as short hashes.

## Input format

CSV with a header row, a JSON array, or JSON lines. Column aliases are
accepted (`user_id` or `user`, `timestamp` or `ts` or `created_at`,
`segment` or `plan`, and similar). Timestamps accept RFC 3339,
`2006-01-02 15:04:05`, plain dates, and epoch seconds or milliseconds.
Rows with a feature count as feature usage. Rows without one are
lifecycle events such as `signup` and `activated`. Exact duplicate
rows are removed and counted. Invalid rows refuse the whole input with
every problem listed, because a silently dropped row quietly changes
an adoption rate.

## Usage

```sh
go run ./cmd/adoptiongrid demo
go run ./cmd/adoptiongrid eval
go run ./cmd/adoptiongrid analyze examples/events.csv --config examples/config.json
go run ./cmd/adoptiongrid analyze events.jsonl --format markdown
go run ./cmd/adoptiongrid analyze events.csv --out reports/
```

Exit codes: 0 success, 1 evaluation failure, 2 refused input or bad
flags.

Config fields, all optional: `activation_event`,
`activation_window_days` (default 7), `power_min_active_days`
(default 8), `churn_inactive_days` (default 21), `max_cohort_weeks`
(default 12). Unknown fields and out-of-range values are refused.

## Demo data

`demo` runs a deterministic generated dataset: 438 users across eight
weekly cohorts, three plans, and five features. Activation is 54.3%.
Search leads adoption at 57.5% while integrations sit at 13.2%. Team
week 4 retention is 83.6% against 27.9% for free, which is the segment
story the grid exists to surface. The same seed produces the same data
on every machine.

## Evaluation

`eval` runs 19 labeled gates over a hand-built six-user dataset whose
adoption, cohort cells, weighted curve, funnel, segment splits, power
share, and churn tiers are known exactly, plus parser, dedupe, refusal,
hashing, and determinism checks. The cohort gate pins the censoring
rule: the last week of each cohort is pending, never zero.

## Architecture

- `internal/model` event, config, and report types.
- `internal/ingest` CSV, JSON, and JSON lines parsing, alias handling,
  dedupe, config validation, refusals with every problem listed.
- `internal/analyze` adoption, activation, funnel, cohort grid with
  censoring, segment splits, power users, churn risk.
- `internal/export` text, Markdown, escaped HTML, and JSON reports.
- `internal/sample` the deterministic demo dataset.
- `internal/eval` the labeled gates.

Design decisions and tradeoffs are in
[docs/architecture.md](docs/architecture.md).

## Limits

- Cohorts are weekly and start at first sight, so an export that starts
  mid-life for existing users treats them as a new cohort. Export from
  signup or accept the left-censoring.
- Retention means any feature use in the week. Per-feature retention
  curves are a natural next slice.
- Churn risk is recency based. It does not model declining frequency
  inside the active window yet.
- Segment is one value per user. Multi-dimensional splits need a wider
  config.

## Roadmap

- Per-feature cohort retention and adoption by cohort week.
- Frequency decline signal in churn risk, with a save-list export.
- Daily and monthly cohort periods behind the same censoring rule.
- Statistical comparison between segments with confidence intervals.

## License

MIT. See [LICENSE](LICENSE).
