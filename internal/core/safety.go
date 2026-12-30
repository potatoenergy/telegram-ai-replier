package core

import (
	"math/rand"
	"strings"
	"time"
	"unicode/utf8"
)

type SafetyFilter struct {
	ignoredIDs  map[int64]bool
	patterns    []string
	probability float64
	minDelay    int
	maxDelay    int
	maxLength   int
}

func NewSafetyFilter(ids []int64, patterns []string, probability float64, minDelay, maxDelay, maxLength int) *SafetyFilter {
	m := make(map[int64]bool, len(ids))
	for _, id := range ids {
		m[id] = true
	}
	lower := make([]string, 0, len(patterns))
	for _, p := range patterns {
		lower = append(lower, strings.ToLower(p))
	}
	return &SafetyFilter{
		ignoredIDs: m, patterns: lower, probability: probability,
		minDelay: minDelay, maxDelay: maxDelay, maxLength: maxLength,
	}
}

func (s *SafetyFilter) ShouldIgnore(userID int64, username, firstName string) bool {
	if s.ignoredIDs[userID] {
		return true
	}
	u, f := strings.ToLower(username), strings.ToLower(firstName)
	for _, p := range s.patterns {
		if (u != "" && strings.Contains(u, p)) || (f != "" && strings.Contains(f, p)) {
			return true
		}
	}
	return false
}

func (s *SafetyFilter) ShouldRespond() bool {
	if s.probability >= 1.0 {
		return true
	}
	if s.probability <= 0.0 {
		return false
	}
	return rand.Float64() <= s.probability
}

func (s *SafetyFilter) HumanizedDelay() time.Duration {
	ms := s.minDelay
	if s.minDelay < s.maxDelay {
		ms = s.minDelay + rand.Intn(s.maxDelay-s.minDelay+1)
	}
	if ms < 0 {
		ms = 0
	}
	return time.Duration(ms) * time.Millisecond
}

func (s *SafetyFilter) Truncate(text string) string {
	if utf8.RuneCountInString(text) <= s.maxLength {
		return text
	}
	r := []rune(text)
	if s.maxLength <= 3 {
		return string(r[:s.maxLength])
	}
	return string(r[:s.maxLength-3]) + "..."
}