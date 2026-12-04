// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"strings"

	"github.com/squalor-xyz/ork/internal/slicercli"
)

const nearDuplicateMin = 0.5

const whyContainmentMin = 0.6

// whyContainsTitle compares unique title content words against the Why text.
// Extra words in Why do not dilute the share of the title that is present.
func whyContainsTitle(why, title string) bool {
	words, content := titleWords(title), titleWords(why)
	if len(words) == 0 {
		return false
	}
	matched := 0
	for word := range words {
		if content[word] {
			matched++
		}
	}
	return float64(matched)/float64(len(words)) >= whyContainmentMin
}

// NearDuplicateTitles returns similar, unfinished items in list order. Titles
// are compared as sets of ASCII content words using the Jaccard index.
func NearDuplicateTitles(title, selfID string, open []slicercli.Item, min float64) []string {
	var ids []string
	for _, item := range open {
		if item.ID == selfID || item.Status == "done" || item.Status == "retired" {
			continue
		}
		if similarTitles(title, item.Title, min) {
			ids = append(ids, item.ID)
		}
	}
	return ids
}

// NearDoneTitles returns similar done items in list order, excluding self.
func NearDoneTitles(title, selfID string, items []slicercli.Item, min float64) []string {
	var ids []string
	for _, item := range items {
		if item.ID != selfID && item.Status == "done" && similarTitles(title, item.Title, min) {
			ids = append(ids, item.ID)
		}
	}
	return ids
}

func similarTitles(a, b string, min float64) bool {
	words, other := titleWords(a), titleWords(b)
	intersection := 0
	for word := range words {
		if other[word] {
			intersection++
		}
	}
	union := len(words) + len(other) - intersection
	return union > 0 && float64(intersection)/float64(union) >= min
}

const (
	nearTitleMinShare = 0.8
	nearTitleMinWords = 3
)

// titleNearlyMatches reports whether two titles match exactly or nearly
// (S1026, adj 920): at least nearTitleMinShare of the content words of the
// shorter title appear in the other, and at least nearTitleMinWords are shared.
func titleNearlyMatches(a, b string) bool {
	words, other := titleWords(a), titleWords(b)
	shared := 0
	for word := range words {
		if other[word] {
			shared++
		}
	}
	smaller := min(len(words), len(other))
	return shared >= nearTitleMinWords && float64(shared) >= nearTitleMinShare*float64(smaller)
}

func titleWords(title string) map[string]bool {
	words := make(map[string]bool)
	for _, word := range strings.FieldsFunc(strings.ToLower(title), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	}) {
		if len(word) < 2 {
			continue
		}
		switch word {
		case "an", "and", "are", "as", "at", "be", "because", "both", "by", "can", "for", "from", "in", "into", "is", "it", "its", "may", "no", "not", "of", "on", "or", "so", "such", "that", "the", "then", "this", "to", "when", "whether", "with", "your":
			continue
		}
		words[word] = true
	}
	return words
}
