package app

import (
	"github.com/commondatageek/delivery-forecast/counts"
	"github.com/commondatageek/delivery-forecast/issues"
)

// CountRequest asks for the outstanding-work report.
type CountRequest struct {
	Issues         []issues.Issue
	counts.Options // Teams, Since
}

// CountResult is the outcome of RunCount.
type CountResult struct {
	Warnings  []string
	Scope     TeamScope
	Projects  []counts.Project
	Total     int
	ShowTeams bool // more than one team in scope
}

// Validate exists so every request has one; count has nothing to check.
func (r CountRequest) Validate() error { return nil }

// RunCount folds the non-terminal issues into the per-project report.
func RunCount(req CountRequest) (*CountResult, error) {
	res := &CountResult{}
	if err := req.Validate(); err != nil {
		return res, err
	}
	opts := req.Options

	filtered, scope, err := scopeTeams(req.Issues, opts.Teams)
	res.Scope = scope
	if err != nil {
		return res, err
	}

	pmCounts, activity := counts.Aggregate(toCountsIssues(filtered))
	if len(pmCounts) == 0 {
		res.Warnings = append(res.Warnings, "no outstanding (non-terminal) issues found for the given filters")
	}

	res.Projects, res.Total = counts.Compute(pmCounts, activity, opts.Since)
	res.ShowTeams = len(scope.Teams) > 1
	return res, nil
}
