package phrases

import (
	"math"
	"slices"
	"strings"

	"assistant/internal/speech"
)

const (
	sameWord     = 0.85
	shortestWord = 3
	strangeShare = 0.65
	enoughShare  = 0.5
	someShare    = 0.3
	littleShare  = 0.18
	mostPhrases  = 0.5
	sureWords    = 2
	sureLead     = 1.5
)

var common = map[string]bool{
	"que": true, "qual": true, "quais": true, "como": true, "quando": true, "quanto": true, "quantos": true, "onde": true, "quem": true,
	"para": true, "pra": true, "com": true, "sem": true, "uma": true, "isso": true, "esse": true, "essa": true, "este": true, "esta": true,
	"meu": true, "minha": true, "dos": true, "das": true, "mais": true, "muito": true, "nao": true, "tem": true, "ter": true, "tenho": true,
	"serve": true, "servem": true, "significa": true, "fica": true, "faz": true, "faco": true, "fazer": true, "ser": true, "sao": true, "foi": true,
	"vai": true, "vou": true, "quero": true, "posso": true, "pode": true, "usar": true, "uso": true, "estou": true, "estao": true, "depois": true,
}

type Subject struct {
	Request string
	Phrase  string
	Share   float64
	Sure    bool
}

type Subjects struct {
	abbreviations map[string]string
	first         map[string]string
	words         map[string]map[string]bool
	uses          map[string]int
	main          map[string]string
}

func NewSubjects(examples []Example, abbreviations map[string]string, isSubject func(request string) bool) *Subjects {
	subjects := &Subjects{abbreviations: abbreviations, first: map[string]string{}, words: map[string]map[string]bool{}, uses: map[string]int{}, main: map[string]string{}}
	phrases, inside := map[string]int{}, map[string]map[string]int{}
	seen := map[string]map[string]bool{}
	for _, example := range examples {
		if seen[example.Request] == nil {
			seen[example.Request], inside[example.Request] = map[string]bool{}, map[string]int{}
			if isSubject(example.Request) {
				subjects.first[example.Request] = example.Phrase
				subjects.words[example.Request] = seen[example.Request]
			}
		}
		phrases[example.Request]++
		words := strings.Fields(speech.Simplify(example.Phrase, abbreviations))
		slices.Sort(words)
		for _, word := range slices.Compact(words) {
			if strings.HasPrefix(word, "{") || fillers[word] {
				continue
			}
			inside[example.Request][word]++
			if !seen[example.Request][word] {
				seen[example.Request][word] = true
				subjects.uses[word]++
			}
		}
	}
	for request := range subjects.words {
		for word, times := range inside[request] {
			if subjects.uses[word] == 1 && telling(word) && float64(times) >= mostPhrases*float64(phrases[request]) {
				subjects.main[word] = request
			}
		}
	}
	return subjects
}

type evidence struct {
	weight float64
	own    int
	main   int
}

func (s *Subjects) Find(text string) []Subject {
	said := map[string]bool{}
	for _, token := range speech.Tokens(speech.Normalize(text), s.abbreviations) {
		if !fillers[token.Word] {
			said[token.Word] = true
		}
	}
	total, found := 0.0, map[string]evidence{}
	for word := range said {
		known, uses := s.closest(word)
		if uses == 0 {
			if len(word) >= longWord {
				total += strangeShare * s.weight(1)
			}
			continue
		}
		weight := s.weight(uses)
		total += weight
		for request, words := range s.words {
			if words[known] {
				seen := found[request]
				seen.weight += weight
				if uses == 1 && telling(known) {
					seen.own++
				}
				if s.main[known] == request {
					seen.main++
				}
				found[request] = seen
			}
		}
	}
	return s.rank(found, total)
}

func (s *Subjects) rank(found map[string]evidence, total float64) []Subject {
	var ranked []Subject
	for request, seen := range found {
		share := seen.weight / total
		if seen.main > 0 && share >= littleShare || seen.own >= sureWords && share >= someShare {
			ranked = append(ranked, Subject{Request: request, Phrase: s.first[request], Share: share})
		}
	}
	slices.SortFunc(ranked, func(a, b Subject) int {
		if a.Share != b.Share {
			if a.Share > b.Share {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Request, b.Request)
	})
	if len(ranked) > 0 {
		best := found[ranked[0].Request]
		ranked[0].Sure = best.main > 0 && best.own >= sureWords && ranked[0].Share >= enoughShare
		for request, seen := range found {
			if request != ranked[0].Request && seen.weight*sureLead > best.weight {
				ranked[0].Sure = false
			}
		}
	}
	return ranked
}

func (s *Subjects) weight(uses int) float64 {
	return math.Log(1 + float64(len(s.words))/float64(uses*uses))
}

func telling(word string) bool {
	return len(word) >= shortestWord && !common[word]
}

func (s *Subjects) closest(word string) (string, int) {
	if uses := s.uses[word]; uses > 0 {
		return word, uses
	}
	best, likeness := "", 0.0
	for known := range s.uses {
		if same := similar(known, word); same >= sameWord && (same > likeness || same == likeness && known < best) {
			best, likeness = known, same
		}
	}
	return best, s.uses[best]
}
