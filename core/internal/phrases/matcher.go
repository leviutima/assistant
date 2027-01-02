package phrases

import (
	"math"
	"slices"
	"strings"
	"unicode"

	"assistant/internal/speech"
)

const (
	Certain       = 0.72
	Possible      = 0.4
	Margin        = 0.06
	unknownWeight = 2.5
	fillerWeight  = 0.2
	captureCost   = 0.3
	literalScore  = 0.85
	longestSlot   = 24
	longWord      = 4
	rareWeight    = 3.9
)

var fillers = map[string]bool{
	"ai": true, "entao": true, "cara": true, "mano": true, "ne": true, "ja": true, "por": true, "favor": true,
	"la": true, "so": true, "agora": true, "aqui": true, "oi": true, "ola": true, "ei": true, "tipo": true, "ainda": true,
}

type Example struct {
	Request string
	Phrase  string
}

type SlotCheck func(request, slot, text string) bool

type Match struct {
	Request string
	Phrase  string
	Score   float64
	Slots   map[string]string
	Swapped bool
	Guess   bool
}

type pattern struct {
	example Example
	words   []string
	slots   []string
	weight  float64
}

type Matcher struct {
	patterns      []pattern
	weights       map[string]float64
	abbreviations map[string]string
	accepts       SlotCheck
}

func New(examples []Example, abbreviations map[string]string, accepts SlotCheck) *Matcher {
	matcher := &Matcher{abbreviations: abbreviations, accepts: accepts, weights: map[string]float64{}}
	seen := map[string]bool{}
	for _, example := range examples {
		phrase := speech.Simplify(example.Phrase, abbreviations)
		if phrase == "" || seen[phrase] {
			continue
		}
		seen[phrase] = true
		found := pattern{example: example, words: strings.Fields(phrase)}
		found.slots = make([]string, len(found.words))
		unique := map[string]bool{}
		for index, word := range found.words {
			if strings.HasPrefix(word, "{") {
				found.slots[index] = strings.Trim(word, "{}")
			} else if !unique[word] {
				unique[word] = true
				matcher.weights[word]++
			}
		}
		matcher.patterns = append(matcher.patterns, found)
	}
	for word, uses := range matcher.weights {
		matcher.weights[word] = math.Log(1 + float64(len(matcher.patterns))/uses)
		if fillers[word] {
			matcher.weights[word] = fillerWeight
		}
	}
	for index := range matcher.patterns {
		matcher.patterns[index].weight = matcher.total(matcher.patterns[index])
	}
	return matcher
}

func (m *Matcher) Find(text string) []Match {
	text = speech.Normalize(text)
	tokens := speech.Tokens(text, m.abbreviations)
	if len(tokens) == 0 || len(tokens) > 60 {
		return nil
	}
	best := map[string]Match{}
	for _, candidate := range m.patterns {
		found, matched := m.align(candidate, text, tokens)
		if matched && found.Score > best[found.Request].Score {
			best[found.Request] = found
		}
	}
	matches := make([]Match, 0, len(best))
	for _, match := range best {
		if match.Score >= Possible {
			matches = append(matches, match)
		}
	}
	slices.SortFunc(matches, func(a, b Match) int {
		if a.Score != b.Score {
			if a.Score > b.Score {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Request, b.Request)
	})
	return matches
}

func Clear(matches []Match) bool {
	if len(matches) == 0 || matches[0].Score < Certain {
		return false
	}
	return len(matches) == 1 || matches[0].Score-matches[1].Score >= Margin ||
		len(matches[0].Slots) == 0 && matches[0].Score >= literalScore && len(matches[1].Slots) > 0
}

type step struct {
	cost    float64
	covered float64
	hits    int
	next    [2]int
	taken   int
	done    bool
}

func (m *Matcher) align(candidate pattern, text string, tokens []speech.Token) (Match, bool) {
	rows, columns := len(candidate.words)+1, len(tokens)+1
	steps := make([]step, rows*columns)
	at := func(row, column int) *step { return &steps[row*columns+column] }

	var solve func(row, column int) *step
	solve = func(row, column int) *step {
		current := at(row, column)
		if current.done {
			return current
		}
		*current = step{cost: math.Inf(1), done: true}
		if row == rows-1 && column == columns-1 {
			current.cost = 0
			return current
		}
		try := func(cost, covered float64, hits, nextRow, nextColumn, taken int) {
			following := solve(nextRow, nextColumn)
			if total := cost + following.cost; total < current.cost {
				*current = step{
					cost: total, covered: covered + following.covered, hits: hits + following.hits,
					next: [2]int{nextRow, nextColumn}, taken: taken, done: true,
				}
			}
		}
		if row < rows-1 && candidate.slots[row] != "" {
			for size := 1; column+size < columns && size <= longestSlot; size++ {
				said := tokens[column : column+size]
				if !onlyFillers(said) && m.accepts(candidate.example.Request, candidate.slots[row], span(text, said)) {
					try(captureCost*float64(size), 0, 0, row+1, column+size, size)
				}
			}
		} else if row < rows-1 {
			weight := m.weights[candidate.words[row]]
			try(weight, 0, 0, row+1, column, 0)
			if column < columns-1 {
				if likeness := similar(candidate.words[row], tokens[column].Word); likeness > 0 {
					other := m.weigh(tokens[column].Word)
					if likeness < 1 {
						other = weight
					}
					try((weight+other)*(1-likeness), other, 1, row+1, column+1, 0)
				}
			}
		}
		if column < columns-1 {
			weight := m.weigh(tokens[column].Word)
			try(weight, weight, 0, row, column+1, 0)
		}
		return current
	}

	start := solve(0, 0)
	if math.IsInf(start.cost, 1) || start.hits == 0 {
		return Match{}, false
	}
	match := Match{Request: candidate.example.Request, Phrase: candidate.example.Phrase, Slots: map[string]string{}}
	match.Score = 1 - start.cost/(candidate.weight+start.covered)
	missing, strange := false, false
	for row, column := 0, 0; row != rows-1 || column != columns-1; {
		current := at(row, column)
		if current.taken > 0 {
			match.Slots[candidate.slots[row]] = span(text, tokens[column:column+current.taken])
		}
		switch next := current.next; {
		case next[1] == column:
			missing = missing || m.tells(candidate.words[row])
		case next[0] == row:
			strange = strange || m.unknown(tokens[column].Word)
		}
		row, column = current.next[0], current.next[1]
	}
	match.Swapped = missing && strange
	return match, true
}

func (m *Matcher) tells(word string) bool {
	return !fillers[word] && (len(word) >= longWord || m.weights[word] >= rareWeight)
}

func (m *Matcher) unknown(word string) bool {
	_, known := m.weights[word]
	return !known && !fillers[word]
}

func (m *Matcher) weigh(word string) float64 {
	if fillers[word] {
		return fillerWeight
	}
	if weight, known := m.weights[word]; known {
		return weight
	}
	return unknownWeight
}

func (m *Matcher) total(candidate pattern) float64 {
	sum := 0.0
	for index, word := range candidate.words {
		if candidate.slots[index] == "" {
			sum += m.weights[word]
		}
	}
	return sum
}

func onlyFillers(tokens []speech.Token) bool {
	return !slices.ContainsFunc(tokens, func(token speech.Token) bool { return !fillers[token.Word] })
}

func span(text string, tokens []speech.Token) string {
	return text[tokens[0].Start:tokens[len(tokens)-1].End]
}

func similar(known, said string) float64 {
	if known == said {
		return 1
	}
	if squeeze(known) == squeeze(said) {
		return 0.95
	}
	short, long := known, said
	if len(short) > len(long) {
		short, long = long, short
	}
	if len(short) < 4 || strings.ContainsFunc(short+long, unicode.IsDigit) {
		return 0
	}
	if strings.HasPrefix(long, short) && len(long)-len(short) <= 2 {
		return 0.92
	}
	likeness := 1 - float64(distance(known, said))/float64(len(long))
	if likeness < 0.7 {
		return 0
	}
	return likeness
}

func squeeze(word string) string {
	return string(slices.Compact([]rune(word)))
}

func distance(a, b string) int {
	from, to := []rune(a), []rune(b)
	before, previous := []int(nil), make([]int, len(to)+1)
	for column := range previous {
		previous[column] = column
	}
	for row := 1; row <= len(from); row++ {
		current := make([]int, len(to)+1)
		current[0] = row
		for column := 1; column <= len(to); column++ {
			change := 1
			if from[row-1] == to[column-1] {
				change = 0
			}
			current[column] = min(previous[column]+1, current[column-1]+1, previous[column-1]+change)
			if row > 1 && column > 1 && from[row-1] == to[column-2] && from[row-2] == to[column-1] {
				current[column] = min(current[column], before[column-2]+1)
			}
		}
		before, previous = previous, current
	}
	return previous[len(to)]
}
