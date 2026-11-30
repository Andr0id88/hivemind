# Routing with recorded merge outcomes

Automatic routing starts with quota: installed providers with known room rank
ahead of unknown, low, exhausted and unavailable providers. Room means at least
20% remaining in the tightest live window and no forecast of running out before
reset. Unlimited plans qualify. A stale or reset reading is unknown, not empty.
Explicit provider choices continue to bypass automatic selection.

For work with a recognized kind, recorded local merges and discards can influence
the selection. They are observed outcomes, not a calibrated code-quality score.
The repository's language is considered first, then the same kind across languages.

## No matching history on the quota choice

An alternative can replace a quota choice with **zero ended tasks in the selected
kind/language bucket** only if:

- Both providers have known healthy room and are installed.
- The alternative has at least **9 ended tasks** in that bucket.
- At least **8/9 of those tasks were merged**, calculated as an exact ratio.

Thus 8/9, 9/9 and 16/18 qualify; 8/8 has too small a sample, while 8/10 falls below
the rate threshold. This is a conservative fixed policy, not an inferred statistical
confidence level. One to four observations on the quota choice are not treated as
zero history. Without a qualifying alternative, quota wins and the explanation
states which history rule applies.

Among qualifying alternatives, the highest merge ratio wins. Equal ratios prefer
more quota remaining, then lexical provider ID. Extra sample size beyond the minimum
does not receive an invented weight. The explanation names both choices' quota,
the selected outcome counts, the zero-history bucket and the threshold.

Zero matching Go fixes can qualify for this exception even if the quota choice
has a record of Python fixes. If the exact-language bucket cannot decide, routing
falls back to the kind across all languages and labels the explanation accordingly.

## Established records

The existing comparison is preserved: both choices need at least five ended tasks
in the selected bucket, and the alternative's merge rate must be at least 25
percentage points higher. This older comparison allows known room or unknown
quota for the alternative; it never promotes a known-low, exhausted or unavailable
provider. The stricter requirement that both quotas are known healthy applies to
the new zero-history exception. Unknown or unclassified work remains quota-only.

## Separate evidence and limits

Only whether a task ended merged or discarded contributes to this record. Review
findings, pre-merge check failures, destination retest failures and pipeline verify
failures remain visible in their existing evidence panels. No uncalibrated penalty
weight is assigned to them, and a later failure does not silently rewrite a local
merge outcome. A merge can reflect a user's tradeoff; a discard can reflect a
cancelled requirement. Neither proves or disproves code quality by itself.

Resetting the track record excludes earlier task endings. It does not delete the
tasks, reviews or check evidence. Routing with no new matching history returns to
quota until the thresholds are met again.

The board and `hive route --for` use this policy. Basic quota-only `Pick` callers
are unchanged. Tests cover thresholds, cold starts, language fallback, short and
established histories, deterministic ties, stale/reset/forecast/exhausted quota,
unlimited plans, unavailable providers and the recorded selection explanation.
