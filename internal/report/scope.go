package report

import (
	"fmt"
	"io"
)

// Scope writes the team-scope line that heads a text report, followed by a
// blank line. label is app.TeamScope.Label(); nothing is written when it is
// empty (no -teams given), so single-team reports are unchanged.
func Scope(w io.Writer, label string) {
	if label != "" {
		fmt.Fprintf(w, "Scope: %s\n\n", label)
	}
}
