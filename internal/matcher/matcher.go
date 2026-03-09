package matcher

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Match represents a keyword match result.
type Match struct {
	UserID  int64
	Keyword string
}

// Matcher performs keyword matching against message text.
type Matcher struct{}

// New creates a new Matcher.
func New() *Matcher {
	return &Matcher{}
}

// FindMatches checks the message text against all keyword subscriptions
// and returns the list of matches. It uses case-insensitive matching
// with word boundary awareness for better precision.
//
// keywordUsers: map[keyword][]userID (keywords stored as-is from user input)
func (m *Matcher) FindMatches(text string, keywordUsers map[string][]int64) []Match {
	if text == "" || len(keywordUsers) == 0 {
		return nil
	}

	lowerText := strings.ToLower(text)

	var matches []Match
	seen := make(map[int64]map[string]bool) // avoid duplicate notifications

	for keyword, userIDs := range keywordUsers {
		lowerKeyword := strings.ToLower(keyword)
		if lowerKeyword == "" {
			continue
		}

		if !containsKeyword(lowerText, lowerKeyword) {
			continue
		}

		for _, userID := range userIDs {
			if seen[userID] == nil {
				seen[userID] = make(map[string]bool)
			}
			if seen[userID][lowerKeyword] {
				continue
			}
			seen[userID][lowerKeyword] = true

			matches = append(matches, Match{
				UserID:  userID,
				Keyword: keyword,
			})
		}
	}

	return matches
}

// containsKeyword checks if text contains the keyword with word-boundary
// awareness. For CJK characters, simple substring matching is used since
// CJK text doesn't have word boundaries. For Latin text, it checks that
// the match is not in the middle of a larger word.
func containsKeyword(text, keyword string) bool {
	idx := 0
	for {
		pos := strings.Index(text[idx:], keyword)
		if pos == -1 {
			return false
		}
		absPos := idx + pos

		// Check if the keyword contains any CJK character.
		// If so, substring match is sufficient.
		if containsCJK(keyword) {
			return true
		}

		// For non-CJK keywords, check word boundaries.
		leftOK := absPos == 0 || !isWordChar(prevRune(text, absPos))
		rightEnd := absPos + len(keyword)
		rightOK := rightEnd >= len(text) || !isWordChar(nextRune(text, rightEnd))

		if leftOK && rightOK {
			return true
		}

		idx = absPos + 1
		if idx >= len(text) {
			return false
		}
	}
}

// containsCJK checks if the string contains any CJK character.
func containsCJK(s string) bool {
	for _, r := range s {
		if isCJK(r) {
			return true
		}
	}
	return false
}

// isCJK checks if a rune is a CJK character.
func isCJK(r rune) bool {
	return unicode.Is(unicode.Han, r) ||
		unicode.Is(unicode.Hangul, r) ||
		unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r)
}

// isWordChar checks if a rune is a word character (letter, digit, or underscore).
func isWordChar(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

// prevRune returns the rune immediately before byte index i in s.
// If decode fails, returns utf8.RuneError.
func prevRune(s string, i int) rune {
	r, _ := utf8.DecodeLastRuneInString(s[:i])
	return r
}

// nextRune returns the rune starting at byte index i in s.
// If decode fails, returns utf8.RuneError.
func nextRune(s string, i int) rune {
	r, _ := utf8.DecodeRuneInString(s[i:])
	return r
}
