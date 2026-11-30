package app

import (
	"fmt"
	"sort"
	"strings"

	"github.com/commondatageek/delivery-forecast/issues"
)

// AllTeams is the -teams value that selects every team, combined.
const AllTeams = "all"

// DistinctTeamKeys returns the sorted, deduplicated, non-empty team keys
// present in items — the in-memory equivalent of Store.DistinctTeamKeys, so
// the team list works identically for every source.
func DistinctTeamKeys(items []issues.Issue) []string {
	seen := make(map[string]bool)
	var keys []string
	for _, it := range items {
		if it.TeamKey == "" || seen[it.TeamKey] {
			continue
		}
		seen[it.TeamKey] = true
		keys = append(keys, it.TeamKey)
	}
	sort.Strings(keys)
	return keys
}

// TeamCount is one team in an issue set and how many issues it holds.
type TeamCount struct {
	Team   string // as first spelled in the data; issues.NoTeam for issues without a team
	Issues int
}

// foldTeam is the form team names are compared in: case and surrounding
// whitespace ignored.
func foldTeam(name string) string { return strings.ToUpper(strings.TrimSpace(name)) }

// teamOf returns the name it's listed under: its trimmed TeamKey, or
// issues.NoTeam when that is empty.
func teamOf(it issues.Issue) string {
	if name := strings.TrimSpace(it.TeamKey); name != "" {
		return name
	}
	return issues.NoTeam
}

// TeamCounts lists the teams in items. Team keys are compared
// case-insensitively and named by their first spelling; issues with no team
// key form the team issues.NoTeam. Sorted by name, issues.NoTeam last.
func TeamCounts(items []issues.Issue) []TeamCount {
	index := make(map[string]int)
	var out []TeamCount
	for _, it := range items {
		name := teamOf(it)
		k := foldTeam(name)
		i, ok := index[k]
		if !ok {
			i = len(out)
			index[k] = i
			out = append(out, TeamCount{Team: name})
		}
		out[i].Issues++
	}
	none := foldTeam(issues.NoTeam)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := foldTeam(out[i].Team), foldTeam(out[j].Team)
		if (a == none) != (b == none) {
			return b == none
		}
		return a < b
	})
	return out
}

// TeamScope records how a run was scoped by team, for report headers and
// manifests.
type TeamScope struct {
	Given   bool     // -teams was passed
	All     bool     // ... as AllTeams
	Teams   []string // the teams in scope, as spelled in the data
	InScope int      // issues in scope
	Loaded  int      // issues loaded
}

// Label is the one-line description of the scope a report shows, e.g.
// "team ENG (5 of 12 issues)". It is "" when -teams was not given, so
// single-team data renders exactly as it did before team scoping existed.
func (s TeamScope) Label() string {
	switch {
	case !s.Given:
		return ""
	case s.All && len(s.Teams) != 1:
		return fmt.Sprintf("all %d teams (%d issues)", len(s.Teams), s.InScope)
	case len(s.Teams) == 1:
		return fmt.Sprintf("team %s (%d of %d issues)", s.Teams[0], s.InScope, s.Loaded)
	default:
		return fmt.Sprintf("teams %s (%d of %d issues)", strings.Join(s.Teams, ", "), s.InScope, s.Loaded)
	}
}

// scopeTeams applies the -teams choice to the loaded issue set, before any
// other scoping (project, milestone, sample window), and is the one place
// every analysis command gets its team rule from:
//
//   - no -teams: fine when items hold at most one team; an error naming the
//     teams otherwise, so several teams are never combined by accident;
//   - AllTeams (alone): every issue;
//   - names: those teams' issues; a name matching no team is an error.
//
// Errors are *FieldError on "teams". An empty items is never an error.
func scopeTeams(items []issues.Issue, teams []string) ([]issues.Issue, TeamScope, error) {
	present := TeamCounts(items)
	scope := TeamScope{Given: len(teams) > 0, Loaded: len(items)}
	names := func(keep func(TeamCount) bool) []string {
		var out []string
		for _, tc := range present {
			if keep(tc) {
				out = append(out, tc.Team)
			}
		}
		return out
	}
	everything := func() ([]issues.Issue, TeamScope, error) {
		scope.Teams = names(func(TeamCount) bool { return true })
		scope.InScope = len(items)
		return items, scope, nil
	}
	fail := func(format string, args ...any) ([]issues.Issue, TeamScope, error) {
		return nil, scope, &FieldError{Fields: []string{"teams"}, Msg: fmt.Sprintf(format, args...)}
	}

	if !scope.Given {
		if len(present) > 1 {
			counted := make([]string, len(present))
			example := present[0] // the largest real team; NoTeam sorts last, so never present[0]
			for i, tc := range present {
				counted[i] = fmt.Sprintf("%s (%d)", tc.Team, tc.Issues)
				if tc.Issues > example.Issues && foldTeam(tc.Team) != foldTeam(issues.NoTeam) {
					example = tc
				}
			}
			return fail("this data holds %d teams: %s\nchoose with -teams (e.g. -teams %s), or -teams %s to combine them",
				len(present), strings.Join(counted, ", "), quoteTeam(example.Team), AllTeams)
		}
		return everything()
	}

	want := make(map[string]bool, len(teams))
	for _, t := range teams {
		want[foldTeam(t)] = true
	}
	if want[foldTeam(AllTeams)] {
		if len(want) > 1 {
			return fail("-teams: %q can't be combined with team names", AllTeams)
		}
		scope.All = true
		return everything()
	}
	if len(items) == 0 {
		for _, t := range teams {
			scope.Teams = append(scope.Teams, strings.TrimSpace(t))
		}
		return items, scope, nil
	}

	have := make(map[string]bool, len(present))
	for _, tc := range present {
		have[foldTeam(tc.Team)] = true
	}
	var unknown []string
	for _, t := range teams {
		if k := foldTeam(t); !have[k] {
			have[k] = true // report a repeated name once
			unknown = append(unknown, fmt.Sprintf("%q", strings.TrimSpace(t)))
		}
	}
	if len(unknown) > 0 {
		noun := "team"
		if len(unknown) > 1 {
			noun = "teams"
		}
		return fail("-teams: no %s %s in this data; teams are: %s", noun, strings.Join(unknown, ", "),
			strings.Join(names(func(TeamCount) bool { return true }), ", "))
	}

	scoped := make([]issues.Issue, 0, len(items))
	for _, it := range items {
		if want[foldTeam(teamOf(it))] {
			scoped = append(scoped, it)
		}
	}
	scope.Teams = names(func(tc TeamCount) bool { return want[foldTeam(tc.Team)] })
	scope.InScope = len(scoped)
	return scoped, scope, nil
}

// quoteTeam returns name as it can be typed after -teams in a shell.
func quoteTeam(name string) string {
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-', r == '.':
		default:
			return `"` + name + `"`
		}
	}
	return name
}
