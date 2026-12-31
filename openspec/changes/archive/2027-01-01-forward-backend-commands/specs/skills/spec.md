## MODIFIED Requirements

### Requirement: Skill activation and reference expansion

A `/skill-name` token SHALL be recognised case-insensitively at the start of a message or after
whitespace. `handleSlashCommand()` SHALL return `(false, nil)` for a known skill; a non-built-in
slash that is neither a skill nor a backend command SHALL error. The send path SHALL run
`expandSkillReferences(text, skills)` before dispatch. The chat row SHALL show the typed text;
`stripLocalAgentSkillBlocks` SHALL elide skill blocks on history restore.

#### Scenario: Skill token recognition

- **GIVEN** a `/skill-name` token at the start of a message or mid-prose preceded by whitespace
- **WHEN** the input is scanned for skill references
- **THEN** token characters `[A-Za-z0-9_-]` are matched against known skills case-insensitively

#### Scenario: Slash command deferred to the send path

- **GIVEN** input whose first `/`-prefixed token names a known skill
- **WHEN** `handleSlashCommand()` processes it
- **THEN** it returns `(false, nil)` and defers to the regular Enter-handler send path
- **AND** `handleSlashCommand()` lives in `commands.go` and `expandSkillReferences` in `skills.go`

#### Scenario: Unknown slash command

- **GIVEN** a `/`-prefixed token that is not a built-in, a known skill or a backend command
- **WHEN** `handleSlashCommand()` processes it
- **THEN** an error system message is produced

#### Scenario: Mid-prose reference expanded

- **GIVEN** the message `run /review on the diff`
- **WHEN** `expandSkillReferences` runs before dispatch
- **THEN** a `<local-agent-skill name="review">` block wraps the skill body
- **AND** the `/review` token is replaced with `the "review" skill above`
- **AND** each unique matched skill produces one `<local-agent-skill name="...">…</local-agent-skill>`
  block, ordered by first occurrence in the prose
- **AND** the canonical name in the replacement comes from the skill's frontmatter, regardless of how
  the user typed it

```
Please use the following skill:

<local-agent-skill name="review">
<skill body>
</local-agent-skill>

run the "review" skill above on the diff
```

#### Scenario: Multiple distinct skills

- **GIVEN** prose referencing two distinct known skills
- **WHEN** the references are expanded
- **THEN** the plural preamble `Please use the following skills:` is used and one envelope is emitted per skill, ordered by first occurrence

#### Scenario: Bare skill message

- **GIVEN** input whose entire trimmed text is a single `/skill-name`
- **WHEN** the reference is expanded
- **THEN** the prose collapses to `use the "<name>" skill above immediately`

#### Scenario: History reload strips skill envelopes

- **WHEN** user messages are restored from history
- **THEN** `stripLocalAgentSkillBlocks` (`history.go`) elides the preamble line, every `<local-agent-skill>...</local-agent-skill>` block, and the `System:` catalog lines

#### Scenario: Visible row versus history reload

- **GIVEN** the user sent `run /review on the diff`
- **WHEN** the message is shown live
- **THEN** the visible chat row shows the user-typed text
- **AND** on history reload the rendered text reflects the post-substitution payload, because the
  gateway has no record of the original prose — a known cosmetic divergence
