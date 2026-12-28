package notices

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

var monday = time.Date(2026, 12, 28, 15, 0, 0, 0, time.UTC)

func minutes(values ...float64) []Sample {
	samples := make([]Sample, len(values))
	for index, value := range values {
		samples[index] = Sample{At: monday.Add(time.Duration(index-len(values)+1) * time.Minute), Value: value}
	}
	return samples
}

func repeated(value float64, times int) []float64 {
	values := make([]float64, times)
	for index := range values {
		values[index] = value
	}
	return values
}

func TestJudgesOnlyWhatLasts(t *testing.T) {
	rule := ruleNamed("memory")
	for name, test := range map[string]struct {
		samples []Sample
		now     time.Time
		want    verdict
	}{
		"nothing measured":       {nil, monday, unsure},
		"high long enough":       {minutes(append(repeated(20, 5), repeated(95, 11)...)...), monday, broken},
		"high for a moment":      {minutes(append(repeated(20, 20), repeated(95, 5)...)...), monday, unsure},
		"one good value between": {minutes(append(append(repeated(95, 15), 20), repeated(95, 5)...)...), monday, unsure},
		"at the limit":           {minutes(repeated(90, 20)...), monday, healthy},
		"just came back":         {minutes(append(repeated(95, 20), 20, 20)...), monday, unsure},
		"old data":               {minutes(repeated(95, 20)...), monday.Add(10 * time.Minute), unsure},
	} {
		if got := judge(rule, test.samples, test.now).verdict; got != test.want {
			t.Errorf("%s: got %d, want %d", name, got, test.want)
		}
	}
	gap := minutes(repeated(95, 20)...)
	for index := range 12 {
		gap[index].At = gap[index].At.Add(-20 * time.Minute)
	}
	if got := judge(rule, gap, monday).verdict; got != unsure {
		t.Errorf("time without data counted as broken: %d", got)
	}
}

func routine(random *rand.Rand, at time.Time) float64 {
	value := 25.0
	if at.Hour() >= 19 && at.Hour() < 23 {
		value = 55
	}
	if weekend(at) {
		value += 10
	}
	return value + random.NormFloat64()*3
}

func history(random *rand.Rand, now time.Time, days int) []Hour {
	var hours []Hour
	for at := now.AddDate(0, 0, -days).Truncate(time.Hour); at.Before(now); at = at.Add(time.Hour) {
		hours = append(hours, Hour{Hour: at, Median: routine(random, at)})
	}
	return hours
}

func TestLearnsWhatIsNormalWithoutFalseAlarms(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	alarms, missed, checks := 0, 0, 0
	for day := range 14 {
		for hour := range 24 {
			now := monday.AddDate(0, 0, day).Truncate(24 * time.Hour).Add(time.Duration(hour)*time.Hour + 30*time.Minute)
			normal, known := normalAt(history(random, now, 30), now)
			if !known {
				t.Fatal("30 days are enough to know")
			}
			rule := habitRule("memory.used", normal)
			checks++
			usual, strange := routine(random, now), routine(random, now)+40
			if rule.broken(usual) {
				alarms++
			}
			if !rule.broken(strange) {
				missed++
			}
		}
	}
	if float64(alarms)/float64(checks) > 0.01 || float64(missed)/float64(checks) > 0.05 {
		t.Fatalf("%d checks: %d false, %d missed", checks, alarms, missed)
	}
}

func TestDoesNotGuessBeforeTwoWeeks(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	if _, known := normalAt(history(random, monday, 13), monday); known {
		t.Fatal("13 days are not enough")
	}
	if _, known := normalAt(nil, monday); known {
		t.Fatal("nothing is not enough")
	}
}

func TestRecentWeeksWeighMore(t *testing.T) {
	var hours []Hour
	for _, hour := range history(rand.New(rand.NewPCG(1, 2)), monday, 56) {
		hour.Median = 20
		if monday.Sub(hour.Hour) < 21*24*time.Hour {
			hour.Median = 60
		}
		hours = append(hours, hour)
	}
	if normal, _ := normalAt(hours, monday); math.Abs(normal.Value-60) > 1 {
		t.Fatalf("got %v", normal)
	}
}

func TestChoosesWhenToSpeak(t *testing.T) {
	zone := time.FixedZone("home", -3*3600)
	at := func(day, hour, minute int) time.Time { return time.Date(2026, 12, day, hour, minute, 0, 0, zone) }
	for name, test := range map[string]struct {
		now, last, want time.Time
		urgent          bool
	}{
		"during the day":         {at(28, 15, 0), time.Time{}, at(28, 15, 0), false},
		"late at night":          {at(28, 23, 30), time.Time{}, at(29, 7, 0), false},
		"before the morning":     {at(28, 3, 0), time.Time{}, at(28, 7, 0), false},
		"urgent at night":        {at(28, 3, 0), time.Time{}, at(28, 3, 0), true},
		"said an hour ago":       {at(28, 15, 0), at(28, 14, 0), at(28, 20, 0), false},
		"said before the night":  {at(28, 20, 0), at(28, 19, 0), at(29, 7, 0), false},
		"urgent, said just now":  {at(28, 3, 0), at(28, 2, 0), at(28, 8, 0), true},
		"said yesterday already": {at(28, 15, 0), at(27, 14, 0), at(28, 15, 0), false},
	} {
		if got := dueAt(test.now, test.last, test.urgent); !got.Equal(test.want) {
			t.Errorf("%s: got %s, want %s", name, got, test.want)
		}
	}
}
