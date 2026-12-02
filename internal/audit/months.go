package audit

import (
	"fmt"
	"time"
)

// retentionMonths is how far back the audit log can hold data: the container
// TTL is 180 days, so a partition older than this month is always empty.
const retentionMonths = 7

const monthLayout = "2006-01"

// monthOf is the partition month for an enqueued time.
func monthOf(t time.Time) string { return t.UTC().Format(monthLayout) }

// prevMonth steps a YYYY-MM back one month, across year boundaries.
func prevMonth(month string) (string, error) {
	t, err := time.Parse(monthLayout, month)
	if err != nil {
		return "", fmt.Errorf("bad month %q: %w", month, err)
	}
	return t.AddDate(0, -1, 0).Format(monthLayout), nil
}

// oldestMonth is the earliest month still worth querying at now.
func oldestMonth(now time.Time) string {
	n := now.UTC()
	return time.Date(n.Year(), n.Month()-retentionMonths, 1, 0, 0, 0, 0, time.UTC).Format(monthLayout)
}

// nextMonth is the month to continue with once month is exhausted. ok is
// false when it would fall before the retention floor. YYYY-MM compares
// correctly as a string.
func nextMonth(month string, now time.Time) (next string, ok bool, err error) {
	next, err = prevMonth(month)
	if err != nil {
		return "", false, err
	}
	return next, next >= oldestMonth(now), nil
}
