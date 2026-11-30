# Implementation plan: team scoping

Status: **implemented** (Phases A–D, 2026-11-29).
Written 2026-11-29.

One file can hold several teams' (or work queues') issues — a Jira export of
a shared project is the motivating case. This plan makes "which team is this
forecast for?" a question every analysis command asks, instead of one the
user has to remember:

1. `-teams` becomes **mandatory whenever the loaded data holds more than one
   team**, on every analysis command, with `-teams all` as the explicit way
   to combine them.
2. The `sim` commands gain `-teams` (today they have no team scoping at all).
3. `forecast import` gains a declarative `team` rule, so a mapping file can
   say which rows belong to which team.
4. `check` and the web UI show the teams a file holds.

"Team" is the existing canonical field (`team_key`/`team_name`); the docs
describe it as "team or work queue". No new field, no schema change, no
filter language.

---

## 1. Why this shape

Facts from the code and from a trial import of the real export (2026-11-29):

- `aging`, `cfd`, `count` and `history` already take `-teams`
  (`params.AddTeams`) and filter with `issues.Filter{Teams: ...}`. The
  `sim` commands reject it: `flag provided but not defined: -teams`.
- With several teams and no `-teams`, those four commands only append a
  warning (`app.BlendingTeamsWarning`) and run on everything. `sim` doesn't
  warn.
- `-teams` with a name that matches nothing silently yields an empty set.
- Issues with an empty `team_key` are invisible: `app.DistinctTeamKeys`
  skips them, and any `-teams` run drops them.
- The web UI already renders `-teams` as a text box plus clickable chips fed
  from the loaded file's team list (`team-list` kind in
  `internal/web/static/js/form.js`, `summary.teams`). `metaByFlag` already
  has a `teams` entry, so a sim command that registers `-teams` gets the
  widget without a `meta.go` change.
- Import can already fill `team_key` from any column, but a raw column makes
  poor teams: mapping the export's `Labels` column straight through produced
  23 "teams" (several of them tags, two differing only by case) and left 266
  of 928 issues with no team.

Rejected alternatives:

- **A general filter flag (`-where` with a small query language).** A filter
  typed per run is the one people forget; non-technical users won't write
  expressions; it needed a parser, an attributes store and a schema change.
  It can still be added later for ad-hoc slices ("bugs only"); nothing here
  blocks it.
- **One output file per team at import.** Can't forget to filter, but needs a
  mapping and a re-import per team, and nothing stops picking the wrong file.

## 2. Decisions

| # | Decision |
|---|---|
| D1 | The team check is made on the **loaded issue set**, before any other scoping (`-project`, `-milestone`, sample windows). One rule for every command. |
| D2 | If the loaded set holds **more than one team** and `-teams` is not given, the command fails. Applies to `sim items/days/probability/backtest`, `aging`, `cfd`, `history` **and `count`** (no exemptions among analysis commands). |
| D3 | `-teams all` (case-insensitive, alone) means every team, combined. `all` mixed with other names is an error. A team literally named `all` can't be selected by itself. |
| D4 | Issues with an empty `team_key` form a team shown and selected as `(none)`. It counts toward "more than one team". A set where *every* issue is teamless is one team, so files without a team column behave as today. |
| D5 | Teams are compared case-insensitively (as `issues.Filter` already does). Display uses the spelling first seen in the data. |
| D6 | A `-teams` name that matches no team in the loaded set is an error listing the teams, not an empty result. |
| D7 | With one team (or none), nothing is required and output is unchanged — existing single-team golden files must not change. |
| D8 | `check`, `import`, `linear sync`, `linear teams`, `serve` are not analysis commands and never require `-teams`. `check` instead reports the teams. `linear sync`'s own `-teams` keeps its meaning. |
| D9 | The import `team` rule sets `team_key` and `team_name` to the same mapped name. A row matching no entry is an **error** unless the rule says `unmatched: <name>` or `unmatched: exclude`. |
| D10 | When a row has several values in the rule's column (a repeated header such as Jira's `Labels`), the **first entry in the rule's `values` list (YAML order)** that equals any of them wins. |
| D11 | Naming stays "team": flag `-teams`, mapping key `team`. |

D1 changes one existing nuance: `history -project P` currently warns only
when *P's* issues span teams; after this plan it requires `-teams` whenever
the *file* does.

## 3. Behavior

### 3.1 The error

```
this data holds 4 teams: PAYMENTS (156), PLATFORM (151), SUPPORT (111), (none) (266)
choose with -teams (e.g. -teams PAYMENTS), or -teams all to combine them
```

- Returned as `*app.FieldError{Fields: []string{"teams"}}`, so the web UI
  highlights the Teams field and the CLI prints the plain message.
- Teams sorted by name, `(none)` last; counts are issues in the loaded set.
- Unknown name (D6): `-teams: no team "PAYMENT" in this data; teams are:
  PAYMENTS, PLATFORM, SUPPORT, (none)`, same `FieldError` fields.

### 3.2 Scope in the output

When `-teams` was given (including `all`), text and HTML reports carry one
scope line, e.g. `Scope: team PAYMENTS (156 of 684 issues)` or
`Scope: all 4 teams (684 issues)`. Machine formats (CSV, JSON series) are
unchanged. Text reports get the line from `report.Scope`, called by both
adapters ahead of the renderer; HTML reports from `aging.Meta.Scope` and
`cfd.FlowHealth.Scope`; the web result from `scope` in the result event.
Sim manifests gain `data.teams` (the resolved names, issue counts in scope
and loaded); `schema_version` goes to 4. Nothing is printed when `-teams`
was not given (single-team data), per D7.

### 3.3 Config files and the web UI

`teams: all` or `teams: [PAYMENTS]` in a `-config` file works through the
existing `fs.Set` path. In the web UI the same error surfaces on the Teams
field; Phase D adds counts, an `all` chip and a `(none)` chip.

### 3.4 The import `team` rule

```yaml
team:
  column: Labels            # any header; a repeated header is read in full
  values:                   # <value in the export>: <team name>
    Payments: Payments
    Billing: Payments
    Infra: Platform
    Helpdesk: Support
  unmatched: Other          # or `exclude`; omit to make unmatched rows an error
```

- Works for any column: labels, components, tracker project, an Asana
  section, or `Assignee` (person → team).
- Can't be combined with `columns.team_key` or `columns.team_name` (same
  pattern as `status` vs `columns.status`). A column that already names the
  team needs no rule: `team_key: <header>` still works.
- Matching follows the mapping's existing rule: case and surrounding
  whitespace ignored, nothing fuzzier. Two `values` keys equal by that rule
  are an error.
- Team names: non-empty, no comma, not `all` or `(none)`; two names that
  differ only by case are an error.
- Unmatched rows with no `unmatched` key: one `*DataError` problem listing
  the distinct unmatched values with row counts (most frequent first, up to
  20, then "and N more"), with `(empty)` for rows whose column is blank.
  That list is how a user discovers what to put under `values`.
- `unmatched: exclude` drops the rows and counts them in the report as
  `excluded N no team match`.
- The import report gains a `team` block shaped like the `status` block:
  each team, its count, and the values that produced it.

## 4. Phases

One commit per numbered step; each compiles and passes `just test`. Tests
listed in a step are part of it. Never commit the real export or anything
derived from it; fixtures are synthetic.

### Phase A — one scoping rule (aging, cfd, count, history) — done

As built: the `@M` golden cases kept their names and gained `-teams all`;
the "teams required" errors are new `err-*-teams-required` cases; `@P`
(`partial-teams.csv`) is the fixture with teamless issues. The README,
`DATA_REQUIREMENTS.md` and `CLAUDE.md` lines that described the old warning
were updated here rather than in step 16.

1. **`issues`: `(none)` and case-insensitive team listing.**
   `issues.NoTeam = "(none)"`; `Filter.Teams` entry `(none)` matches an empty
   `TeamKey`. Tests in `issues/filter_test.go`.
2. **`internal/app/teams.go`: `scopeTeams`.**
   `scopeTeams(items, teams) (scoped []issues.Issue, scope TeamScope, err error)`
   implements D1–D7: lists teams with counts (`TeamCounts(items)`, exported
   for `Summarize` and `check`), resolves `all`, rejects unknown names,
   returns the §3.1 errors. `TeamScope{Given bool, All bool, Teams []string,
   InScope, Loaded int}` with a `Label()` for §3.2. Delete
   `BlendingTeamsWarning`. Table tests: one team, no teams, several teams ×
   (unset, one, several, `all`, `all` + name, unknown, `(none)`, case
   variants).
3. **Use it in `RunAging`, `RunCFD`, `RunCount`, `RunHistory`** in place of
   the inline `issues.Filter{Teams: ...}` + warning. `history` applies
   project/milestone after team scoping. `count`'s `ShowTeams` becomes "more
   than one team in scope". Each result carries the `TeamScope`.
4. **Scope line** in the text/HTML renderers (`aging`, `cfd` HTML, `history`
   text, `count`) and the web result views. Update `-teams` help text in
   `internal/params` ("required when the data holds more than one team;
   `all` combines them").
5. **Golden files.** The `@M` cases without `-teams` (`aging-multiteam`,
   `cfd-multiteam`, `count-multiteam`, `count-multiteam-grouped`,
   `history-multiteam`) become expected-error cases; add `-teams all` twins
   that keep the old output (minus the warning, plus the scope line). Add an
   unknown-team case and a `(none)` case (new fixture with blank
   `team_key` rows). Regenerate with `-update` and review the diff;
   single-team goldens must be byte-identical. `web_parity_test.go` stays
   green.

### Phase B — `-teams` on sim — done

As built: the flag is registered once in `params.AddSim`, so all four
subcommands and their web forms get it; `SimRun.TeamScope` carries the scope
and an unexported `scoped` slice hands the team-scoped issues to
`sim backtest`; the manifest section is `data.teams`
(`given`, `all`, `names`, `issues_in_scope`, `issues_loaded`).

6. **`SimBase.Teams`; `preparePool` calls `scopeTeams` first**, before
   `completedForPool`. `SimRun` carries the `TeamScope`. `sim backtest`
   scopes the loaded set once, before both `backtestIssueSet` and the pool.
   Tests in `simpool_test.go` and `sim_backtest_test.go`.
7. **Register `-teams` in `params.NewSim*`** (shared sim flag block in
   `internal/params/sim.go`). Web forms pick it up via the existing
   `metaByFlag["teams"]`; `TestMeta_CoversEveryFlag` stays green.
8. **Scope line in `internal/report/sim.go` and `backtest.go`, the web sim
   views, and the manifest** (`data.teams`, `schema_version` 4;
   update manifest tests and docs).
9. **Golden cases:** sim on `@M` without `-teams` (error), with one team,
   with `all`.

### Phase C — the import `team` rule — done

As built: the golden cases use the synthetic fixture's repeated `Sprint`
column (`team-jira-mapping.yaml`, `team-unmatched-jira-mapping.yaml`), so
the fixture itself is unchanged. The web Import page shows the text report,
so it needed no view change. `exclude` joined `all` and `(none)` as names a
team can't have. A team the rule names but no row matched is reported with
a count of 0.

10. **`importmap.Parse`: `TeamRule`** (`Column`, `Values []TeamMatch` in YAML
    order, `Unmatched`, `ExcludeUnmatched`), strict keys, the validations in
    §3.4. Tests in `mapping_test.go`.
11. **`importmap.Apply`:** header check (repeated header allowed without
    `pick`), per-row match (D10), unmatched handling, `Report.Teams`
    (`[]TeamCount{Team, N, Via}`) and the `excluded` line. Tests in
    `apply_test.go`, including a repeated-header fixture.
12. **`report.Import` prints the `team` block; the web Import view renders
    it.** Extend the synthetic Jira fixture (`testdata/jira-export-sample.csv`)
    only if needed; otherwise add a small second fixture. Golden case for an
    import with a `team` rule and one for the unmatched error.
13. **Template and docs:** commented `team:` example in
    `templates/jira-cloud-csv.yaml`; a "Team" section in
    `docs/IMPORT_MAPPING.md`.

### Phase D — discovery and polish — done

As built: `check` prints the teams block only when there is more than one
team, so single-team `check` output is unchanged. `app.DistinctTeamKeys` is
gone (`TeamCounts` replaced its last caller). The summary and `check` JSON
carry teams as `{name, issues, completed}`. Most of step 16's docs had
already landed with Phases A–C.

14. **`check` prints a teams block** (name, issue count, completed count) and,
    when there is more than one, the line "analysis commands need -teams".
    `app.DatasetSummary.Teams` becomes name + count; update the web DTO.
15. **Web:** team chips show counts and include `(none)` when present and an
    `all` chip; the Teams field shows "required: this file holds N teams"
    when the summary has more than one. Data bar keeps its team list.
    `TestStatic_ImportsResolve` and `go test -race ./internal/web/...` stay
    green.
16. **Docs:** README ("Getting your data in", a short "Several teams in one
    file" section), `DATA_REQUIREMENTS.md` (`team_key` row), `CLAUDE.md`
    (replace the blending-warning descriptions; note `scopeTeams`).

## 5. Compatibility

- **Breaking:** a multi-team file or database that used to run with a warning
  now fails until `-teams` is given. Fix for existing setups: add
  `teams: all` (or a team list) to each config file. Release notes must say
  so.
- Single-team and teamless data: no change in behavior or output.
- No SQLite schema change; no change to the CSV/JSON file shape.

## 6. Open questions

None blocking. Possible follow-ups, deliberately out of scope:

- An optional `-teams` on `check`, to report readiness for one team.
- A `team` rule keyed on more than one column.
- A general filter for slices that aren't teams (issue type, label).
