# Agent Skills Specification

## Purpose

Agent skills are locally-stored prompt templates that users can inject into a chat session via slash commands (e.g. `/review`). They allow users to define reusable instructions without modifying gateway configuration. A skill can be invoked on its own (`/review`) or referenced mid-message (`use /review on the diff`). This spec covers the skill file format, startup discovery, catalog injection into the session, activation and reference expansion, tab completion, UI commands, and how new skills are added.

## Requirements

### Requirement: Skill file format

Each skill SHALL live in its own directory and MUST contain a `SKILL.md` file with YAML frontmatter. The frontmatter MUST provide both a `name` and a `description` — both are required. The body is arbitrary markdown and SHALL be sent verbatim to the agent when the skill is activated.

```
---
name: review
description: Perform a code review
---

Please review the following code for correctness, style, and potential bugs. Be concise.
```

#### Scenario: Well-formed skill file

- **GIVEN** a directory containing a `SKILL.md` with `name` and `description` in its frontmatter and a markdown body
- **WHEN** the skill is activated
- **THEN** the body is sent verbatim to the agent

#### Scenario: Missing required frontmatter

- **GIVEN** a `SKILL.md` missing either `name` or `description`
- **WHEN** skills are discovered
- **THEN** the file is not a valid skill because both `name` and `description` are required

### Requirement: Startup skill discovery

Skills SHALL be discovered at startup by `discoverSkills()` in `internal/tui/skills.go`, which scans the
`.agents/skills` and `.agent/skills` directories under the CWD and then under `~`. CWD directories SHALL
be scanned first — if two skills share the same `name`, the first one found wins. Symlinked skill
directories SHALL be resolved via `os.Stat`. Discovery SHALL run as a Bubble Tea command in
`chatModel.Init()` and return a `skillsDiscoveredMsg`.

#### Scenario: Scan order and duplicate name resolution

- **GIVEN** two skills with the same `name`, one under a CWD directory and one under a home directory
- **WHEN** `discoverSkills()` scans the four directories in order
- **THEN** the CWD skill is found first and wins
- **AND** the scan order is: `<cwd>/.agents/skills/*/SKILL.md`, `<cwd>/.agent/skills/*/SKILL.md`,
  `~/.agents/skills/*/SKILL.md`, `~/.agent/skills/*/SKILL.md`

#### Scenario: Symlinked skill directory

- **GIVEN** a skill directory reached via a symlink
- **WHEN** discovery runs
- **THEN** it is resolved via `os.Stat` and included

#### Scenario: Discovery result stored in the model

- **WHEN** discovery completes
- **THEN** a `skillsDiscoveredMsg` is returned and the skill list is stored in `chatModel.skills`

#### Scenario: Discovery runs once per process

- **GIVEN** the application has started and discovery has run
- **WHEN** a new skill file is added on disk
- **THEN** it is not picked up until restart, because skills are discovered once at startup

### Requirement: Skill catalog injection into the session

The agent SHALL NOT receive skill information unless it is explicitly included in a message. The chat
layer SHALL pass the discovered skills through `ChatSendParams.Skills`, and the OpenClaw backend's
`takePendingCatalog()` (`internal/backend/openclaw/openclaw.go`) SHALL prepend a skill listing to the
**first user message** of each session. Lines SHALL be prefixed with `System: ` (see the
`message-rendering` spec). The catalog SHALL be sent only once per session.

#### Scenario: Catalog prepended to the first message

- **GIVEN** discovered skills passed through `ChatSendParams.Skills`
- **WHEN** the first user message of a session is sent
- **THEN** `takePendingCatalog()` prepends the `System: Available agent skills` listing with one `System:   - name: description` line per skill

```
System: Available agent skills (activate with /skill-name):
System:   - review: Perform a code review
```

#### Scenario: Catalog sent once per session

- **GIVEN** the catalog has already been emitted for a session
- **WHEN** further messages are sent, including concurrently
- **THEN** the per-session flag, mutex-guarded, prevents re-emission

> **Detail:** See the `backend-openclaw` spec for the backend-side detail.

### Requirement: Skill activation and reference expansion

A `/skill-name` token SHALL be recognised case-insensitively at the start of a message or mid-prose
after whitespace. `handleSlashCommand()` SHALL return `(false, nil)` when the first token names a known
skill; unknown non-built-in slashes SHALL still produce an error. The send path SHALL run
`expandSkillReferences(text, skills)` before dispatch, per the envelope rules below. The chat
row SHALL show the user-typed text; `stripLocalAgentSkillBlocks` SHALL elide skill blocks on history
restore.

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

- **GIVEN** a `/`-prefixed token that is neither a built-in nor a known skill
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

### Requirement: Skill name tab completion

Skill names SHALL participate in the same completion menu as built-in slash commands.
`matchingSlashCommands(prefix)` (`completion.go`) SHALL return every match for the current prefix —
built-ins in curated order, then skills. Tab SHALL extend the input to the longest common prefix and
cycle shared-prefix matches. Mid-message completion SHALL still work. Completion SHALL only fire when
the cursor sits at the end of the slash token.

#### Scenario: Completion menu lists built-ins then skills

- **GIVEN** a slash-token prefix
- **WHEN** `matchingSlashCommands(prefix)` runs
- **THEN** it returns built-in matches in curated order followed by skill matches
- **AND** the menu rendered between the viewport and input lists them all

#### Scenario: Cycling shared prefixes with Tab

- **GIVEN** multiple skills sharing a prefix
- **WHEN** the user presses Tab repeatedly
- **THEN** the input extends to the longest common prefix and repeated Tab cycles the skills (Shift+Tab cycles back)

> **Detail:** See the `commands` spec (Tab completion) for the cycle/LCP machinery.

#### Scenario: Mid-message completion under the cursor

- **GIVEN** the input `use /rev` with the cursor at the end of the slash token
- **WHEN** the user presses Tab
- **THEN** the slash token under the cursor is resolved regardless of position (`use /rev<TAB>`)

#### Scenario: No completion mid-token

- **GIVEN** the cursor sitting inside a slash token rather than at its end
- **WHEN** completion is attempted
- **THEN** `findSlashTokenAt` returns ok=false and completion does not fire
- **AND** completion fires only when the next character is whitespace or end-of-buffer, because
  inserting mid-token would clobber the trailing characters

### Requirement: Skill UI commands

The system SHALL provide the following commands and reporting behaviour:

| Command | Behaviour |
|---|---|
| `/skills` | Lists all discovered skills with their descriptions |
| `/<name>` | Activates the named skill (alone or with prose) |
| `/help` | Mentions how many skills are loaded |

The count of loaded skills SHALL also appear in the `/stats` table.

#### Scenario: Listing skills

- **WHEN** the user runs `/skills`
- **THEN** all discovered skills are listed with their descriptions

#### Scenario: Loaded-skill count reported

- **WHEN** the user runs `/help` or `/stats`
- **THEN** `/help` mentions how many skills are loaded and the count also appears in the `/stats` table

### Requirement: Adding a new skill

To add a skill, the user SHALL create a directory under one of the scanned paths containing a `SKILL.md`, for example:

```
~/.agents/skills/my-skill/SKILL.md
```

Because skills are discovered once at startup, a restart SHALL be required to pick up new files.

#### Scenario: New skill picked up after restart

- **GIVEN** a new `SKILL.md` created under a scanned path such as `~/.agents/skills/my-skill/SKILL.md`
- **WHEN** the application is restarted
- **THEN** the new skill is discovered
