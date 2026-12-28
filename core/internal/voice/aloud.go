package voice

import (
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	months = []string{
		"janeiro", "fevereiro", "março", "abril", "maio", "junho",
		"julho", "agosto", "setembro", "outubro", "novembro", "dezembro",
	}
	clock   = regexp.MustCompile(`\b([01]?\d|2[0-3]):([0-5]\d)\b`)
	date    = regexp.MustCompile(`\b(0?[1-9]|[12]\d|3[01])/(0?[1-9]|1[0-2])(/\d{4})?\b`)
	aside   = regexp.MustCompile(`\s*\(([^)]*)\)`)
	written = strings.NewReplacer(
		" °C", " graus", "°C", " graus", "%", " por cento", " GB", " gigas", " MB", " megas", `"`, "", "\n", ". ",
	)
)

func aloud(text string, sounds map[string]string) string {
	text = clock.ReplaceAllStringFunc(text, func(said string) string {
		hour, minute, _ := strings.Cut(said, ":")
		if minute == "00" {
			return plain(hour) + " horas"
		}
		return plain(hour) + " e " + plain(minute)
	})
	text = date.ReplaceAllStringFunc(text, func(said string) string {
		parts := strings.Split(said, "/")
		month, _ := strconv.Atoi(parts[1])
		spoken := plain(parts[0]) + " de " + months[month-1]
		if len(parts) == 3 {
			spoken += " de " + parts[2]
		}
		return spoken
	})
	text = aside.ReplaceAllString(text, ", $1,")
	text = pronounce(written.Replace(text), sounds)
	return strings.Join(strings.Fields(text), " ")
}

func pronounce(text string, sounds map[string]string) string {
	names := slices.SortedFunc(maps.Keys(sounds), func(a, b string) int { return len(b) - len(a) })
	for _, name := range names {
		pattern := regexp.MustCompile(`(?i)(^|[^\pL\pN])` + regexp.QuoteMeta(name) + `($|[^\pL\pN])`)
		text = pattern.ReplaceAllString(text, "${1}"+sounds[name]+"${2}")
	}
	return text
}

func plain(number string) string {
	value, _ := strconv.Atoi(number)
	return strconv.Itoa(value)
}
