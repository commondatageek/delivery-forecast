package app

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/commondatageek/delivery-forecast/issues"
	"github.com/commondatageek/delivery-forecast/simulate"
)

func TestUnmatchedExclusionNames(t *testing.T) {
	exc, err := simulate.ParseExclusions([]byte(`{
		"global": ["2025-12-25"],
		"engineers": {
			"alice": ["2026-01-02"],
			"bob": ["2026-01-02"],
			"carol": ["2026-01-02"],
			"zed": ["2026-01-02"],
			"yan": ["2026-01-02"],
			"empty": []
		}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	assignees := map[string]bool{"alice": true}
	got := unmatchedExclusionNames(exc, assignees, []string{"bob", "dave"})
	want := []string{"carol", "yan", "zed"} // sorted; alice (data) and bob (slot) match; "empty" has no entries
	if !reflect.DeepEqual(got, want) {
		t.Errorf("unmatched = %v, want %v", got, want)
	}

	if got := unmatchedExclusionNames(simulate.Exclusions{}, assignees, nil); got != nil {
		t.Errorf("no exclusions: got %v, want nil", got)
	}
}

func TestPreparePool_WarningsInOrder(t *testing.T) {
	b := constantBase()
	b.Issues = append(b.Issues, issues.Issue{ // assigned but with no usable completion record is skipped elsewhere; here: unassigned completed
		Identifier: "U-1", Status: issues.StatusCompleted, CompletedAt: localDay(2025, 1, 4),
	})
	b.TypicalEngineers = []string{"alice", "zed"}
	exc, err := simulate.ParseExclusions([]byte(`{"engineers": {"yan": ["2025-03-03"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	b.Exclusions = exc

	mode, err := b.mode()
	if err != nil {
		t.Fatal(err)
	}
	run, warns, err := preparePool(b, mode, false)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		`-typical-engineers engineer "zed" not found in data`,
		`exclusions: engineer "yan" matches no assignee in the sample data and no -engineers name`,
	}
	if !reflect.DeepEqual(warns, want) {
		t.Errorf("warnings = %q, want %q", warns, want)
	}
	if run.ModeLabel != "1 equivalent engineers" || run.Pool == nil || len(run.PoolIssues) != 10 {
		t.Errorf("run = %+v", run)
	}
}

func TestPreparePool_ValidateErrorKeepsWarnings(t *testing.T) {
	b := constantBase()
	b.TypicalEngineers = []string{"zed"}
	mode, _ := b.mode()
	_, warns, err := preparePool(b, mode, false)
	if err == nil {
		t.Fatal("expected the empty-pool error")
	}
	if want := []string{`-typical-engineers engineer "zed" not found in data`}; !reflect.DeepEqual(warns, want) {
		t.Errorf("warnings = %q, want %q", warns, want)
	}
}

func TestPreparePool_WholeTeamIgnoresPerEngineerExclusions(t *testing.T) {
	b := constantBase()
	b.Engineers, b.WholeTeam = 0, true
	exc, _ := simulate.ParseExclusions([]byte(`{"engineers": {"alice": ["2025-03-03"]}}`))
	b.Exclusions = exc
	mode, _ := b.mode()
	_, warns, err := preparePool(b, mode, false)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"exclusions: per-engineer entries are ignored in -whole-team mode"}; !reflect.DeepEqual(warns, want) {
		t.Errorf("warnings = %q, want %q", warns, want)
	}
}

// The pool is built from the chosen team's issues only, and several teams
// with no choice is an error rather than a combined pool.
func TestPreparePool_ScopesByTeam(t *testing.T) {
	b := constantBase()
	for i := range b.Issues {
		b.Issues[i].TeamKey = "ENG"
	}
	engIssues := len(b.Issues)
	b.Issues = append(b.Issues, issues.Issue{
		Identifier: "D-1", TeamKey: "DATA", Assignee: "dana", Status: issues.StatusCompleted, CompletedAt: localDay(2025, 1, 4),
	})
	mode, err := b.mode()
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = preparePool(b, mode, false)
	var fe *FieldError
	if !errors.As(err, &fe) || !reflect.DeepEqual(fe.Fields, []string{"teams"}) {
		t.Fatalf("no -teams: err = %v, want FieldError on teams", err)
	}

	b.Teams = []string{"eng"}
	run, _, err := preparePool(b, mode, false)
	if err != nil {
		t.Fatal(err)
	}
	if run.Assignees["dana"] || len(run.scoped) != engIssues {
		t.Errorf("ENG pool: assignees = %v, scoped = %d issues, want no dana and %d", run.Assignees, len(run.scoped), engIssues)
	}
	if got, want := run.TeamScope.Label(), fmt.Sprintf("team ENG (%d of %d issues)", engIssues, engIssues+1); got != want {
		t.Errorf("TeamScope = %q, want %q", got, want)
	}

	b.Teams = []string{AllTeams}
	run, _, err = preparePool(b, mode, false)
	if err != nil {
		t.Fatal(err)
	}
	if !run.Assignees["dana"] || !run.TeamScope.All {
		t.Errorf("all teams: assignees = %v, scope = %+v, want dana included", run.Assignees, run.TeamScope)
	}
}
