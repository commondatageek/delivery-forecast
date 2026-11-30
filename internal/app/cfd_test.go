package app

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/commondatageek/delivery-forecast/cfd"
)

const multiTeamCSV = `identifier,team_key,status,project_name,milestone_name,created_at,started_at,completed_at,canceled_at,updated_at
ENG-1,ENG,completed,P,M1,2025-01-02,2025-01-03,2025-01-08,,2025-01-08
ENG-2,ENG,started,P,,2025-01-06,2025-01-07,,,2025-01-15
DATA-1,DATA,completed,Q,,2025-01-05,2025-01-06,2025-01-14,,2025-01-14
DATA-2,DATA,canceled,Q,,2025-01-09,,,2025-01-12,2025-01-12
DATA-3,DATA,backlog,,,2025-01-10,,,,2025-01-10
`

func cfdRequest(t *testing.T, teams ...string) CFDRequest {
	return CFDRequest{
		Issues:  readCSV(t, multiTeamCSV),
		Options: cfd.Options{Teams: teams, Start: localDay(2025, 1, 1), End: localDay(2025, 1, 20)},
	}
}

func TestRunCFD_TeamsRequiredForSeveralTeams(t *testing.T) {
	_, err := RunCFD(cfdRequest(t))
	var fe *FieldError
	if !errors.As(err, &fe) || !strings.HasPrefix(fe.Msg, "this data holds 2 teams: DATA (3), ENG (2)") || !reflect.DeepEqual(fe.Fields, []string{"teams"}) {
		t.Errorf("unscoped: err = %v, want FieldError on teams", err)
	}

	res, err := RunCFD(cfdRequest(t, "DATA"))
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Scope.Label(); got != "team DATA (3 of 5 issues)" || len(res.Warnings) != 0 {
		t.Errorf("Scope = %q, Warnings = %q", got, res.Warnings)
	}

	res, err = RunCFD(cfdRequest(t, AllTeams))
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Scope.Label(); got != "all 2 teams (5 issues)" || res.Health.TotalIssues != 5 {
		t.Errorf("Scope = %q, TotalIssues = %d", got, res.Health.TotalIssues)
	}
}

func TestRunCFD_HealthCounts(t *testing.T) {
	res, err := RunCFD(cfdRequest(t, "DATA"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Health.TotalIssues != 3 || res.Health.SkippedIssues != 0 {
		t.Errorf("TotalIssues=%d SkippedIssues=%d, want 3 and 0", res.Health.TotalIssues, res.Health.SkippedIssues)
	}
	if len(res.Rows) != 20 {
		t.Errorf("rows = %d, want one per day of the 20-day window", len(res.Rows))
	}
}

func TestRunCFD_UnknownTeamIsAnError(t *testing.T) {
	_, err := RunCFD(cfdRequest(t, "NOPE"))
	var fe *FieldError
	if !errors.As(err, &fe) || fe.Msg != `-teams: no team "NOPE" in this data; teams are: DATA, ENG` || !reflect.DeepEqual(fe.Fields, []string{"teams"}) {
		t.Errorf("err = %v, want FieldError on teams", err)
	}
}

func TestRunCFD_NoIssuesWarns(t *testing.T) {
	req := cfdRequest(t)
	req.Issues = nil
	res, err := RunCFD(req)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"no issues found for the given team filter"}; !reflect.DeepEqual(res.Warnings, want) {
		t.Errorf("Warnings = %q, want %q", res.Warnings, want)
	}
}

func TestRunCFD_WindowFieldError(t *testing.T) {
	req := cfdRequest(t)
	req.Start, req.End = req.End, req.Start
	_, err := RunCFD(req)
	var fe *FieldError
	if !errors.As(err, &fe) || !strings.Contains(fe.Msg, "-start must be before -end") || !reflect.DeepEqual(fe.Fields, []string{"start", "end"}) {
		t.Errorf("err = %v", err)
	}
}
