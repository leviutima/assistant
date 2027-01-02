package when

import (
	"fmt"
	"time"
)

const layout = "2006-01-02"

type Day struct{ midnight time.Time }

func DayOf(moment time.Time) Day {
	return date(moment.Year(), moment.Month(), moment.Day())
}

func ParseISO(text string) (Day, bool) {
	midnight, err := time.Parse(layout, text)
	return Day{midnight}, err == nil
}

func (d Day) String() string        { return d.midnight.Format(layout) }
func (d Day) Before(other Day) bool { return d.midnight.Before(other.midnight) }
func (d Day) add(days int) Day      { return Day{d.midnight.AddDate(0, 0, days)} }
func (d Day) distance(from Day) int {
	return int(d.midnight.Sub(from.midnight) / (24 * time.Hour))
}

func (d Day) nextWeekday(weekday int) Day {
	days := (weekday - int(d.midnight.Weekday()) + 7) % 7
	if days == 0 {
		days = 7
	}
	return d.add(days)
}

func (d Day) addMonths(months, monthDay int) Day {
	first := time.Date(d.midnight.Year(), d.midnight.Month()+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	return Day{first.AddDate(0, 0, min(monthDay, last)-1)}
}

func (d Day) nextMonthDay(monthDay int) Day {
	if candidate := d.addMonths(0, monthDay); !candidate.Before(d) {
		return candidate
	}
	return d.addMonths(1, monthDay)
}

func (d Day) Describe(today Day) string {
	switch distance := d.distance(today); {
	case distance == 0:
		return "hoje"
	case distance == 1:
		return "amanhã"
	case distance == -1:
		return "ontem"
	case distance > 1 && distance < 7:
		return weekdayNames[d.midnight.Weekday()]
	}
	text := fmt.Sprintf("%d de %s", d.midnight.Day(), monthNames[d.midnight.Month()-1])
	if d.midnight.Year() != today.midnight.Year() {
		text += fmt.Sprintf(" de %d", d.midnight.Year())
	}
	return text
}

func (d Day) Full() string {
	return fmt.Sprintf("%s, %d de %s de %d", weekdayNames[d.midnight.Weekday()], d.midnight.Day(), monthNames[d.midnight.Month()-1], d.midnight.Year())
}

func Moment(moment, now time.Time) string {
	moment = moment.In(now.Location())
	return fmt.Sprintf("%s às %s", DayOf(moment).Describe(DayOf(now)), moment.Format("15:04"))
}

func Hour(moment, now time.Time) string {
	moment = moment.In(now.Location())
	text := moment.Format("15:04")
	if day, today := DayOf(moment), DayOf(now); day != today {
		text += " de " + day.Describe(today)
	}
	return text
}

func date(year int, month time.Month, day int) Day {
	return Day{time.Date(year, month, day, 0, 0, 0, 0, time.UTC)}
}

func validDate(year, month, day int) (Day, bool) {
	found := date(year, time.Month(month), day)
	return found, found.midnight.Day() == day && int(found.midnight.Month()) == month
}
