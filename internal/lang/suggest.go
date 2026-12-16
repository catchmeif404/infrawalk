package lang

import (
	"fmt"

	"github.com/agext/levenshtein"
)

// maxSuggestDistance is how many edits a "Did you mean" guess may be away.
const maxSuggestDistance = 3

// Suggest returns the closest candidate to given, or "" when none is close.
func Suggest(given string, candidates []string) string {
	best, bestDist := "", maxSuggestDistance+1
	for _, c := range candidates {
		if d := levenshtein.Distance(given, c, nil); d < bestDist {
			best, bestDist = c, d
		}
	}
	return best
}

// DidYouMean returns ` Did you mean "x"?` or "".
func DidYouMean(given string, candidates []string) string {
	if s := Suggest(given, candidates); s != "" {
		return fmt.Sprintf(" Did you mean %q?", s)
	}
	return ""
}
