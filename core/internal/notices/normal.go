package notices

import (
	"math"
	"slices"
	"time"
)

const (
	learningTime = 14 * 24 * time.Hour
	memory       = 56 * 24 * time.Hour
	halfLife     = 14 * 24 * time.Hour
	fewestHours  = 10
	usualSpread  = 4
	toDeviation  = 1.4826
)

type Hour struct {
	Series
	Hour   time.Time
	Median float64
}

type Normal struct {
	Value     float64
	Tolerance float64
}

type weighted struct {
	value  float64
	weight float64
}

func normalAt(hours []Hour, now time.Time) (Normal, bool) {
	var first time.Time
	var similar []weighted
	for _, hour := range hours {
		if first.IsZero() || hour.Hour.Before(first) {
			first = hour.Hour
		}
		local := hour.Hour.In(now.Location())
		age := now.Sub(hour.Hour)
		if age < time.Hour || !closeHours(local.Hour(), now.Hour()) || weekend(local) != weekend(now) {
			continue
		}
		similar = append(similar, weighted{hour.Median, math.Pow(0.5, float64(age)/float64(halfLife))})
	}
	if first.IsZero() || now.Sub(first) < learningTime || len(similar) < fewestHours {
		return Normal{}, false
	}
	middle := median(similar)
	distances := make([]weighted, len(similar))
	for index, item := range similar {
		distances[index] = weighted{math.Abs(item.value - middle), item.weight}
	}
	return Normal{Value: middle, Tolerance: usualSpread * toDeviation * median(distances)}, true
}

func closeHours(a, b int) bool {
	distance := (a - b + 24) % 24
	return distance <= 1 || distance == 23
}

func weekend(moment time.Time) bool {
	return moment.Weekday() == time.Saturday || moment.Weekday() == time.Sunday
}

func median(items []weighted) float64 {
	sorted := slices.Clone(items)
	slices.SortFunc(sorted, func(a, b weighted) int {
		switch {
		case a.value < b.value:
			return -1
		case a.value > b.value:
			return 1
		}
		return 0
	})
	total := 0.0
	for _, item := range sorted {
		total += item.weight
	}
	reached := 0.0
	for _, item := range sorted {
		if reached += item.weight; reached >= total/2 {
			return item.value
		}
	}
	return sorted[len(sorted)-1].value
}
