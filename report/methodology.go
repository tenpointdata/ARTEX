package report

import (
	"fmt"
	"strings"

	"github.com/Autumn-27/artex/methodology"
)

// methodologySection is the report's checklist-completion section: per
// methodology, covered/total, then the items not covered, in progress first,
// capped at reportMaxGaps per methodology. "" when no methodology applies.
//
// The caller owns lookup failure: a failed lookup must fail the report, never
// reach here as an empty slice, or "untested" would read as "nothing to test".
func methodologySection(scores []methodology.Score) string {
	if len(scores) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("## Methodology coverage\n\n")
	b.WriteString("An item is covered only when a recorded test result settles it. An in-progress item was planned or needs follow-up, " +
		"and nothing has settled it yet. An open item has no recorded test at all. Neither is a clean result: both are untested.\n\n")
	for _, s := range scores {
		fmt.Fprintf(&b, "### %s %s\n\n", oneLine(s.Name), oneLine(s.Version))
		fmt.Fprintf(&b, "- Covered: **%d/%d** (%.0f%%), in progress: %d, open: %d\n", s.Covered, s.Total, s.Pct*100, s.InProgress, s.Open)
		pending := s.Pending(reportMaxGaps)
		status := ""
		for _, it := range pending {
			if it.Status != status {
				status = it.Status
				fmt.Fprintf(&b, "\n**%s:**\n\n", pendingHeading(status))
			}
			fmt.Fprintf(&b, "- %s — %s%s\n", codeSpan(it.ID), oneLine(it.Title), itemDetail(it))
		}
		if n := s.InProgress + s.Open - len(pending); n > 0 {
			fmt.Fprintf(&b, "- and %d more not covered (see the coverage API)\n", n)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func pendingHeading(status string) string {
	if status == methodology.StatusInProgress {
		return "In progress, not yet settled (untested)"
	}
	return "Open, no test recorded (untested)"
}

// itemDetail lists the outcomes and citing intents an in-progress item has.
func itemDetail(it methodology.ItemStatus) string {
	var parts []string
	if len(it.Outcomes) > 0 {
		parts = append(parts, "outcomes: "+oneLine(strings.Join(it.Outcomes, ", ")))
	}
	if len(it.Intents) > 0 {
		ids := make([]string, len(it.Intents))
		for i, id := range it.Intents {
			ids[i] = fmt.Sprintf("#%d", id)
		}
		parts = append(parts, "intents "+strings.Join(ids, ", "))
	}
	if len(parts) == 0 {
		return ""
	}
	return " (" + strings.Join(parts, "; ") + ")"
}
