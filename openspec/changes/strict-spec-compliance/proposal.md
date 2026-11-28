## Why

openspec v2.2.0 `--strict` validation fails on all 19 specs with 143 warnings
about requirement text longer than 500 characters. CI enforces strict validation
on main, so every push to main fails until these warnings are addressed.

## What Changes

Shorten every requirement body that exceeds 500 characters. The semantic meaning
of each requirement SHALL be preserved. Where the original requirement mixes
normative statements with illustrative detail or backstory, the detail SHALL be
moved into its scenarios or a new justification section instead of being deleted.

Breakdown:
- Move non-normative exposition (rationale, backstory, implementation notes) from
  requirement bodies into `#### Scenario:` blocks or, where it supports
  understanding without being a testable scenario, into a brief `> **Background**`
  blockquote before the requirement.
- Split requirements that state multiple independent SHALL/MUST clauses so each
  stands as its own requirement with its own scenarios.
- Remove redundant restatements of conventions already recorded in
  `openspec/config.yaml` (e.g. key bindings, British English spelling rules).

## Capabilities

None added or modified — this is a non-functional change to spec prose.

## Impact

All 19 spec files under `openspec/specs/`. No code, tests, or CI configuration
changes.
