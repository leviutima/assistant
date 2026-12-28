package notices

import "time"

const (
	freshness = 5 * time.Minute
	calm      = 5 * time.Minute
	window    = 30 * time.Minute
)

type Series struct {
	Service string
	Name    string
	Label   string
}

type Sample struct {
	Series
	At    time.Time
	Value float64
}

type verdict int

const (
	unsure verdict = iota
	healthy
	broken
)

type finding struct {
	verdict verdict
	since   time.Time
	value   float64
}

func judge(rule Rule, samples []Sample, now time.Time) finding {
	if len(samples) == 0 {
		return finding{}
	}
	newest := samples[len(samples)-1]
	if now.Sub(newest.At) > freshness {
		return finding{}
	}
	failing := rule.broken(newest.Value)
	found := finding{since: newest.At, value: newest.Value}
	for index := len(samples) - 2; index >= 0; index-- {
		sample := samples[index]
		if rule.broken(sample.Value) != failing || found.since.Sub(sample.At) > freshness {
			break
		}
		found.since = sample.At
	}
	lasting := newest.At.Sub(found.since)
	switch {
	case failing && lasting >= rule.Lasting:
		found.verdict = broken
	case !failing && lasting >= calm:
		found.verdict = healthy
	}
	return found
}

func group(samples []Sample) map[Series][]Sample {
	grouped := map[Series][]Sample{}
	for _, sample := range samples {
		grouped[sample.Series] = append(grouped[sample.Series], sample)
	}
	return grouped
}
