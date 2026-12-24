---
module: assets
---

## Motivation

[Issue #38](https://github.com/lurkshark/fireweed/issues/38) reports that
Cue reopened passed audits by hand. Workers and controllers need a way to
report and resolve a disputed frozen assertion.

## Interface

## Added

### new:challenge-guide
The impl playbook MUST show a fireweed-challenge JSON fence in Notes with
ID, eval path, assertion, expected, observed and reproduction fields and
forbid editing frozen tests or issuing a verdict. Evals and audit playbooks
MUST explain scoped correction, original fail-first and independent
re-audit.

### new:review-help
Help MUST list review-challenge and its command page MUST describe reviewer
and independent auditor configuration, review outcomes, interruption
recovery and the difference from a passing eval_fix.

## Modified

## Removed

## Decisions

## Notes

Match the exact JSON keys accepted by save-eval-challenges. Demonstrate a
source frame interval of [304,416) for 19–26 ms at 16 kHz. Document keeping
the 336 frames at 48 kHz in a separate timebase. Keep the ordinary audit
limited to missing assertions.
