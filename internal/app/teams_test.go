package app

import (
	"errors"
	"reflect"
	"testing"

	"github.com/commondatageek/delivery-forecast/issues"
)

func TestDistinctTeamKeys(t *testing.T) {
	items := []issues.Issue{
		{TeamKey: "ENG"}, {TeamKey: "DATA"}, {TeamKey: "ENG"}, {TeamKey: ""},
	}
	got := DistinctTeamKeys(items)
	want := []string{"DATA", "ENG"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got %v, want %v", got, want)
			break
		}
	}
}

// teamIssues builds one issue per team key, identified "<key>-<n>".
func teamIssues(keys ...string) []issues.Issue {
	out := make([]issues.Issue, len(keys))
	for i, k := range keys {
		out[i] = issues.Issue{Identifier: string(rune('A' + i)), TeamKey: k}
	}
	return out
}

func TestTeamCounts(t *testing.T) {
	got := TeamCounts(teamIssues("eng", "", "Data", "ENG", " ", "data", "Ops"))
	want := []TeamCount{{"Data", 2}, {"eng", 2}, {"Ops", 1}, {issues.NoTeam, 2}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("TeamCounts = %v, want %v", got, want)
	}
	if got := TeamCounts(nil); len(got) != 0 {
		t.Errorf("TeamCounts(nil) = %v, want none", got)
	}
}

// TestScopeTeams guards the one team rule every analysis command shares:
// several teams are never combined unless -teams says so.
func TestScopeTeams(t *testing.T) {
	multi := teamIssues("ENG", "DATA", "ENG", "") // A=ENG B=DATA C=ENG D=(none)
	const needTeams = "this data holds 3 teams: DATA (1), ENG (2), (none) (1)\n" +
		"choose with -teams (e.g. -teams DATA), or -teams all to combine them"

	tests := []struct {
		name      string
		items     []issues.Issue
		teams     []string
		wantIDs   string // identifiers in scope, concatenated
		wantLabel string
		wantErr   string
	}{
		{name: "no data, no teams", items: nil},
		{name: "no data, teams given", items: nil, teams: []string{"ENG"}, wantLabel: "team ENG (0 of 0 issues)"},
		{name: "one team, no teams", items: teamIssues("ENG", "ENG"), wantIDs: "AB"},
		{name: "teamless data, no teams", items: teamIssues("", ""), wantIDs: "AB"},
		{name: "one team, named", items: teamIssues("ENG", "ENG"), teams: []string{"eng"}, wantIDs: "AB",
			wantLabel: "team ENG (2 of 2 issues)"},
		{name: "one team, all", items: teamIssues("ENG", "ENG"), teams: []string{"all"}, wantIDs: "AB",
			wantLabel: "team ENG (2 of 2 issues)"},
		{name: "several teams, no teams", items: multi, wantErr: needTeams},
		{name: "one team plus teamless, no teams", items: teamIssues("ENG", ""),
			wantErr: "this data holds 2 teams: ENG (1), (none) (1)\n" +
				"choose with -teams (e.g. -teams ENG), or -teams all to combine them"},
		{name: "several teams, one named", items: multi, teams: []string{"ENG"}, wantIDs: "AC",
			wantLabel: "team ENG (2 of 4 issues)"},
		{name: "several teams, case ignored", items: multi, teams: []string{" data "}, wantIDs: "B",
			wantLabel: "team DATA (1 of 4 issues)"},
		{name: "several teams, two named", items: multi, teams: []string{"ENG", "DATA"}, wantIDs: "ABC",
			wantLabel: "teams DATA, ENG (3 of 4 issues)"},
		{name: "several teams, none", items: multi, teams: []string{"(NONE)"}, wantIDs: "D",
			wantLabel: "team (none) (1 of 4 issues)"},
		{name: "several teams, all", items: multi, teams: []string{"ALL"}, wantIDs: "ABCD",
			wantLabel: "all 3 teams (4 issues)"},
		{name: "all with a name", items: multi, teams: []string{"all", "ENG"},
			wantErr: `-teams: "all" can't be combined with team names`},
		{name: "unknown name", items: multi, teams: []string{"ENG", "OPS"},
			wantErr: `-teams: no team "OPS" in this data; teams are: DATA, ENG, (none)`},
		{name: "unknown names", items: multi, teams: []string{"OPS", "QA", "OPS"},
			wantErr: `-teams: no teams "OPS", "QA" in this data; teams are: DATA, ENG, (none)`},
		{name: "unknown name on one team", items: teamIssues("ENG"), teams: []string{"DATA"},
			wantErr: `-teams: no team "DATA" in this data; teams are: ENG`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scoped, scope, err := scopeTeams(tt.items, tt.teams)
			if tt.wantErr != "" {
				var fe *FieldError
				if !errors.As(err, &fe) || fe.Msg != tt.wantErr || !reflect.DeepEqual(fe.Fields, []string{"teams"}) {
					t.Fatalf("err = %v, want FieldError on teams: %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var ids string
			for _, it := range scoped {
				ids += it.Identifier
			}
			if ids != tt.wantIDs {
				t.Errorf("in scope = %q, want %q", ids, tt.wantIDs)
			}
			if got := scope.Label(); got != tt.wantLabel {
				t.Errorf("Label = %q, want %q", got, tt.wantLabel)
			}
			if scope.InScope != len(scoped) || scope.Loaded != len(tt.items) {
				t.Errorf("scope counts = %d of %d, want %d of %d", scope.InScope, scope.Loaded, len(scoped), len(tt.items))
			}
		})
	}
}

func TestQuoteTeam(t *testing.T) {
	for in, want := range map[string]string{"ENG": "ENG", "Billing Support": `"Billing Support"`, "R&D": `"R&D"`} {
		if got := quoteTeam(in); got != want {
			t.Errorf("quoteTeam(%q) = %q, want %q", in, got, want)
		}
	}
}
