package sqlite

import (
	"regexp"
	"slices"
	"strings"

	"github.com/tim5wang/gmem/bigram"
)

// Keep the FTS representation compatible with existing databases. A query can
// reach an indexed CamelCase word or a phrase of the original snake_case tokens.
// The original document must still contain the same identifier boundaries.
var identifierWord = regexp.MustCompile(`[A-Za-z][A-Za-z0-9]*(?:[_./-][A-Za-z0-9]+)*`)

type lexicalMatch struct {
	terms       map[string]bool
	identifiers map[string]bool
	words       int
	requireID   bool
}

func lexicalEvidence(query string) lexicalMatch {
	match := lexicalMatch{
		terms: make(map[string]bool), identifiers: compoundIdentifiers(query),
	}
	for _, token := range bigram.Tokens(query) {
		word := len(token) >= 2 && token[0] >= 'a' && token[0] <= 'z'
		if _, exists := match.terms[token]; !exists && word {
			match.words++
		}
		match.terms[token] = word
	}
	for _, separated := range match.identifiers {
		if separated {
			match.requireID = true
			break
		}
	}
	return match
}

func (m lexicalMatch) expression(query string) string {
	parts := make([]string, 0, 2*len(m.identifiers))
	for id := range m.identifiers {
		if strings.ContainsAny(id, "./-") {
			parts = append(parts, `"`+strings.Join(bigram.Tokens(id), " ")+`"`)
			continue
		}
		segments := strings.Split(id, "_")
		parts = append(parts, `"`+strings.Join(segments, "")+`"`, `"`+strings.Join(segments, " ")+`"`)
	}
	slices.Sort(parts)
	base := bigram.QueryText(query)
	if len(parts) == 0 {
		return base
	}
	return base + " OR " + strings.Join(parts, " OR ")
}

func (m lexicalMatch) supports(text string) bool {
	if len(m.identifiers) > 0 {
		for key := range compoundIdentifiers(text) {
			if _, exists := m.identifiers[key]; exists {
				return true
			}
			// An explicitly queried basename can match a qualified path.
			// A queried full path still requires the corresponding full key.
			if last := strings.LastIndexByte(key, '/'); last >= 0 && strings.ContainsRune(key[last+1:], '.') {
				if _, exists := m.identifiers[key[last+1:]]; exists {
					return true
				}
			}
		}
		if m.requireID || len(m.terms) == 1 {
			return false
		}
	}

	matched := make(map[string]bool)
	words := 0
	for _, term := range bigram.Tokens(text) {
		word, ok := m.terms[term]
		if !ok || matched[term] {
			continue
		}
		matched[term] = true
		if word {
			words++
		}
	}
	if m.words > 0 {
		return words > 0 && (m.words == 1 || words > 1 || len(matched)*5 >= len(m.terms) && len(matched) > 1)
	}
	return len(matched) > 0 && (len(m.terms) <= 2 || len(matched) >= 2 && len(matched)*5 >= len(m.terms))
}

// Delimited names explicitly constrain retrieval. A case boundary offers a
// spelling equivalence and can coexist with other evidence in a longer query.
func compoundIdentifiers(text string) map[string]bool {
	ids := make(map[string]bool)
	for _, word := range identifierWord.FindAllString(text, -1) {
		if strings.ContainsAny(word, "_./-") {
			ids[strings.ToLower(word)] = true
			continue
		}
		parts := identifierSegments(word)
		if len(parts) > 1 {
			key := strings.Join(parts, "_")
			if _, exists := ids[key]; !exists {
				ids[key] = false
			}
		}
	}
	return ids
}

func identifierSegments(word string) []string {
	var parts []string
	start := 0
	for i := 1; i < len(word); i++ {
		isUpper := word[i] >= 'A' && word[i] <= 'Z'
		afterLower := word[i-1] >= 'a' && word[i-1] <= 'z'
		beforeLower := i+1 < len(word) && word[i+1] >= 'a' && word[i+1] <= 'z'
		if isUpper && (afterLower || beforeLower) {
			parts = append(parts, strings.ToLower(word[start:i]))
			start = i
		}
	}
	return append(parts, strings.ToLower(word[start:]))
}
