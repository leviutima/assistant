package when

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"assistant/internal/speech"
)

var weekdayNames = []string{
	"domingo", "segunda-feira", "terça-feira", "quarta-feira", "quinta-feira", "sexta-feira", "sábado",
}

var monthNames = []string{
	"janeiro", "fevereiro", "março", "abril", "maio", "junho",
	"julho", "agosto", "setembro", "outubro", "novembro", "dezembro",
}

var (
	plainWeekdays = []string{"domingo", "segunda", "terca", "quarta", "quinta", "sexta", "sabado"}
	plainMonths   = []string{
		"janeiro", "fevereiro", "marco", "abril", "maio", "junho",
		"julho", "agosto", "setembro", "outubro", "novembro", "dezembro",
	}
	notWeekdays = regexp.MustCompile(`^ (?:via|vez|parte|chance|etapa|fase|edicao|temporada|opcao|serie|dose|mao)\b`)
)

type rule struct {
	pattern *regexp.Regexp
	read    func(groups []string, today Day) (Day, bool)
}

func dayRule(pattern string, read func([]string, Day) (Day, bool)) rule {
	const before = `\b(?:(?:para|pra|pro|ate|em|no|na)(?: o| a)? |[ao] )?`
	return rule{regexp.MustCompile(before + pattern), read}
}

func fixed(days int) func([]string, Day) (Day, bool) {
	return func(_ []string, today Day) (Day, bool) { return today.add(days), true }
}

var dayRules = []rule{
	dayRule(`depois de amanha\b`, fixed(2)),
	dayRule(`amanha\b`, fixed(1)),
	dayRule(`hoje\b`, fixed(0)),
	{regexp.MustCompile(`\b(?:em|daqui a) (\d{1,3}|uma?) (dia|semana|mes)(?:s|es)?\b`), func(groups []string, today Day) (Day, bool) {
		amount := 1
		if number, err := strconv.Atoi(groups[1]); err == nil {
			amount = number
		}
		switch groups[2] {
		case "mes":
			return today.addMonths(amount, today.midnight.Day()), true
		case "semana":
			amount *= 7
		}
		return today.add(amount), true
	}},
	dayRule(`(?:dia )?(\d{1,2})/(\d{1,2})(?:/(\d{4}|\d{2}))?\b`, func(groups []string, today Day) (Day, bool) {
		return calendarDate(groups[1], number(groups[2]), groups[3], today)
	}),
	dayRule(`(?:dia )?(\d{1,2}) de (`+strings.Join(plainMonths, "|")+`)(?: de (\d{4}))?\b`, func(groups []string, today Day) (Day, bool) {
		return calendarDate(groups[1], position(plainMonths, groups[2])+1, groups[3], today)
	}),
	dayRule(`dia (\d{1,2})\b`, func(groups []string, today Day) (Day, bool) {
		day := number(groups[1])
		return today.nextMonthDay(day), day >= 1 && day <= 31
	}),
	dayRule(`(?:semana que vem|proxima semana)\b`, func(_ []string, today Day) (Day, bool) {
		return today.nextWeekday(1), true
	}),
	dayRule(`(?:mes que vem|proximo mes)\b`, func(_ []string, today Day) (Day, bool) {
		return today.addMonths(1, 1), true
	}),
	dayRule(`(?:(?:est[ae]|proxim[ao]) )?(`+strings.Join(plainWeekdays, "|")+`)(?:-feira| feira)?\b(?: que vem)?`, func(groups []string, today Day) (Day, bool) {
		return today.nextWeekday(position(plainWeekdays, groups[1])), true
	}),
}

var (
	noon      = regexp.MustCompile(`\b(?:ao |a )?meio[- ]dia\b`)
	timeRules = []*regexp.Regexp{
		regexp.MustCompile(`(?:\bate )?(?:\bas? )?\b([01]?\d|2[0-3])(?:h([0-5]\d)?|:([0-5]\d)h?)\b(?: da (manha|tarde|noite))?`),
		regexp.MustCompile(`(?:\bate )?\bas? ([01]?\d|2[0-3])()()(?: horas?)? da (manha|tarde|noite)\b`),
		regexp.MustCompile(`(?:\bate )?\bas? ([01]?\d|2[0-3])()()() horas?\b`),
		regexp.MustCompile(`(?:\bate )?\bas ([01]?\d|2[0-3])()()()$`),
	}
)

type sentence struct {
	letters []rune
	plain   string
}

func newSentence(text string) *sentence {
	s := &sentence{letters: []rune(speech.Normalize(text))}
	folded := make([]rune, len(s.letters))
	for index, letter := range s.letters {
		plain, size := utf8.DecodeRuneInString(speech.Fold(string(letter)))
		if size == 0 {
			plain = letter
		}
		folded[index] = plain
	}
	s.plain = string(folded)
	return s
}

func (s *sentence) cut(start, end int) {
	from, to := utf8.RuneCountInString(s.plain[:start]), utf8.RuneCountInString(s.plain[:end])
	s.letters = append(append(append([]rune{}, s.letters[:from]...), ' '), s.letters[to:]...)
	plain := []rune(s.plain)
	s.plain = string(append(append(append([]rune{}, plain[:from]...), ' '), plain[to:]...))
}

func (s *sentence) takeDay(today Day) (Day, bool) {
	for _, rule := range dayRules {
		for _, found := range rule.pattern.FindAllStringSubmatchIndex(s.plain, -1) {
			if notWeekdays.MatchString(s.plain[found[1]:]) {
				continue
			}
			if day, valid := rule.read(groups(s.plain, found), today); valid {
				s.cut(found[0], found[1])
				return day, true
			}
		}
	}
	return Day{}, false
}

func (s *sentence) takeTime() string {
	if found := noon.FindStringIndex(s.plain); found != nil {
		s.cut(found[0], found[1])
		return "12:00"
	}
	s.plain = strings.TrimRight(s.plain, " .,;!?")
	s.letters = s.letters[:utf8.RuneCountInString(s.plain)]
	for _, pattern := range timeRules {
		found := pattern.FindStringSubmatchIndex(s.plain)
		if found == nil {
			continue
		}
		parts := groups(s.plain, found)
		hour := number(parts[1])
		if (parts[4] == "tarde" || parts[4] == "noite") && hour < 12 {
			hour += 12
		}
		s.cut(found[0], found[1])
		return fmt.Sprintf("%02d:%02d", hour, number(parts[2]+parts[3]))
	}
	return ""
}

func (s *sentence) rest() string {
	return strings.Trim(strings.Join(strings.Fields(string(s.letters)), " "), " ,;-.!?")
}

type Found struct {
	Rest string
	Day  *Day
	Time string
}

func Extract(text string, now time.Time) Found {
	s := newSentence(text)
	found := Found{Time: s.takeTime()}
	if day, known := s.takeDay(DayOf(now)); known {
		found.Day = &day
	}
	found.Rest = s.rest()
	return found
}

func ParseDay(text string, now time.Time) (Day, bool) {
	s := newSentence(text)
	day, known := s.takeDay(DayOf(now))
	return day, known && s.rest() == ""
}

func calendarDate(day string, month int, year string, today Day) (Day, bool) {
	if year != "" {
		full := number(year)
		if len(year) == 2 {
			full += 2000
		}
		return validDate(full, month, number(day))
	}
	found, valid := validDate(today.midnight.Year(), month, number(day))
	if valid && !found.Before(today) {
		return found, true
	}
	return validDate(today.midnight.Year()+1, month, number(day))
}

func groups(text string, found []int) []string {
	parts := make([]string, len(found)/2)
	for index := range parts {
		if start := found[index*2]; start >= 0 {
			parts[index] = text[start:found[index*2+1]]
		}
	}
	return parts
}

func number(text string) int {
	value, _ := strconv.Atoi(text)
	return value
}

func position(names []string, name string) int {
	for index, candidate := range names {
		if candidate == name {
			return index
		}
	}
	return -1
}
