package notices

import "time"

const (
	silence    = 6 * time.Hour
	quietFrom  = 23
	quietUntil = 7

	priorityQuiet  = 2
	priorityNormal = 3
	priorityUrgent = 4
)

func dueAt(now, lastSaid time.Time, urgent bool) time.Time {
	due := now
	if !lastSaid.IsZero() && lastSaid.Add(silence).After(due) {
		due = lastSaid.Add(silence).In(now.Location())
	}
	if urgent || !quiet(due) {
		return due
	}
	morning := time.Date(due.Year(), due.Month(), due.Day(), quietUntil, 0, 0, 0, due.Location())
	if due.Hour() >= quietFrom {
		morning = morning.AddDate(0, 0, 1)
	}
	return morning
}

func quiet(moment time.Time) bool {
	return moment.Hour() >= quietFrom || moment.Hour() < quietUntil
}
