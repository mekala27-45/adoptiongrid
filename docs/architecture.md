# adoptiongrid architecture

## Problem and user

A product manager or analyst with a raw event export who needs adoption,
activation, retention, and churn numbers they can defend in a review.
The definitions matter more than the charts, so every definition is a
named config value with a stated default.

## Decisions

- Censor immature cohort cells. A cohort week that had not finished
  when the data ends is pending and excluded from the weighted curve.
  Treating it as zero is the most common way cohort grids lie, and the
  eval gate pins the behavior with a dataset that ends mid-week.
- Refuse invalid input with every problem listed. Dropping a malformed
  row changes denominators silently. Exact duplicates are the one safe
  removal, and they are counted in the report.
- Activation is explicit. A named event inside a window, or first
  feature use when no event is named. A named event that never appears
  warns instead of reporting a confident zero.
- The funnel is nested by construction. Repeat use and power stages
  count only activated users, so stage shares can be read as drop-off.
- Nearest-rank percentiles. Median averages the middle pair, p90 is an
  observed value. Small samples stay honest instead of interpolating
  precision that is not there.
- Hash user ids in every export. The at-risk list is meant to be
  shared, so it carries `u_` plus ten hex characters of the SHA-256 of
  the id, enough to join back internally, useless outside.
- Deterministic sample data from a small linear congruential generator
  with fixed iteration order. Map iteration order once leaked into the
  generator and changed the dataset between runs; the determinism gate
  caught it and now guards it.
- Standard library only. CSV, JSON, hashing, and time handling are all
  in the standard library, so the binary builds anywhere Go does.

## Tradeoffs

- Weekly cohorts only. Daily grids are noisy for most products and
  monthly grids hide activation problems; weekly is the useful default,
  with period choice on the roadmap.
- First sight defines signup. An export trimmed to recent months makes
  old users look new. The alternative, requiring a signup event, breaks
  exports that lack one, so the limit is documented instead.
- Recency-only churn risk. Frequency decline is a stronger signal but
  needs a baseline window per user; recency tiers plus priority saves
  cover the actionable list today.
- One segment dimension. Plan splits answer most adoption questions;
  arbitrary dimensions wait for a config shape that stays readable.

## Verification

- Unit tests for parsing, aliases, refusals, cohort week math,
  percentile rules, activation fallback, and priority saves.
- 19 eval gates over a hand-built dataset with exact expected values,
  including censored cells and hashed exports.
- Race detector clean. The demo dataset is byte-identical across runs.
