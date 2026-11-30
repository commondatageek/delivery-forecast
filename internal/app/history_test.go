package app

import (
	"errors"
	"reflect"
	"testing"
)

func historyRequest(t *testing.T) HistoryRequest {
	return HistoryRequest{
		Issues:     readCSV(t, multiTeamCSV),
		Teams:      []string{AllTeams},
		End:        localDay(2025, 1, 20),
		WindowDays: 28,
	}
}

func TestRunHistory_InferredStart(t *testing.T) {
	res, err := RunHistory(historyRequest(t))
	if err != nil {
		t.Fatal(err)
	}
	// Earliest created_at in the fixture is ENG-1's 2025-01-02.
	if !res.StartInferred || res.Start.Format("2006-01-02") != "2025-01-02" {
		t.Errorf("Start=%v inferred=%v, want 2025-01-02 inferred", res.Start, res.StartInferred)
	}
	if len(res.Result.Rows) != 19 {
		t.Errorf("rows = %d, want 19 (Jan 2 through Jan 20)", len(res.Result.Rows))
	}

	req := historyRequest(t)
	req.Start = localDay(2025, 1, 5)
	res, err = RunHistory(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StartInferred || res.Start.Format("2006-01-02") != "2025-01-05" {
		t.Errorf("explicit start: Start=%v inferred=%v", res.Start, res.StartInferred)
	}
}

func TestRunHistory_EmptyScopeFieldErrors(t *testing.T) {
	cases := []struct {
		name       string
		mutate     func(*HistoryRequest)
		wantMsg    string
		wantFields []string
	}{
		{"milestone", func(r *HistoryRequest) { r.Project, r.Milestone = "P", "Nope" },
			`no issues found for project "P" milestone "Nope" — check spelling`, []string{"project", "milestone"}},
		{"project", func(r *HistoryRequest) { r.Project = "Nope" },
			`no issues found for project "Nope" — check spelling`, []string{"project"}},
		{"teams", func(r *HistoryRequest) { r.Teams = []string{"NOPE"} },
			`-teams: no team "NOPE" in this data; teams are: DATA, ENG`, []string{"teams"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := historyRequest(t)
			c.mutate(&req)
			_, err := RunHistory(req)
			var fe *FieldError
			if !errors.As(err, &fe) || fe.Msg != c.wantMsg || !reflect.DeepEqual(fe.Fields, c.wantFields) {
				t.Errorf("err = %v, want FieldError{%v, %q}", err, c.wantFields, c.wantMsg)
			}
		})
	}
}

func TestRunHistory_TeamsRequiredOnTheLoadedSet(t *testing.T) {
	const wantMsg = "this data holds 2 teams: DATA (3), ENG (2)\n" +
		"choose with -teams (e.g. -teams DATA), or -teams all to combine them"

	// Project P only has ENG issues, but the rule looks at the loaded set,
	// not at what the project filter leaves.
	for _, project := range []string{"", "P"} {
		req := historyRequest(t)
		req.Teams, req.Project = nil, project
		_, err := RunHistory(req)
		var fe *FieldError
		if !errors.As(err, &fe) || fe.Msg != wantMsg || !reflect.DeepEqual(fe.Fields, []string{"teams"}) {
			t.Errorf("project %q: err = %v, want FieldError on teams", project, err)
		}
	}

	req := historyRequest(t)
	req.Teams, req.Project = []string{"eng"}, "P"
	res, err := RunHistory(req)
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Scope.Label(); got != "team ENG (2 of 5 issues)" || len(res.Warnings) != 0 {
		t.Errorf("Scope = %q, Warnings = %q", got, res.Warnings)
	}
}

func TestRunHistory_ValidateAndEndBeforeStart(t *testing.T) {
	req := historyRequest(t)
	req.WindowDays = 0
	var fe *FieldError
	if _, err := RunHistory(req); !errors.As(err, &fe) || fe.Msg != "-window must be positive" || !reflect.DeepEqual(fe.Fields, []string{"window"}) {
		t.Errorf("window: err = %v", err)
	}

	req = historyRequest(t)
	req.Start, req.End = localDay(2025, 1, 10), localDay(2025, 1, 5)
	if _, err := RunHistory(req); !errors.As(err, &fe) || fe.Msg != "-end must not be before -start (2025-01-10)" || !reflect.DeepEqual(fe.Fields, []string{"end", "start"}) {
		t.Errorf("end before start: err = %v", err)
	}
}
