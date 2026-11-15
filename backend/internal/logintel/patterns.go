package logintel

import (
	"crypto/sha256"
	"encoding/hex"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Fixed lexical rules, not learned templates. Original events are never changed.
var patternVariables = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b|\b(?:[0-9]{1,3}\.){3}[0-9]{1,3}\b|\b[0-9a-f]{16,}\b|\b0x[0-9a-f]+\b|\b[0-9]+(?:\.[0-9]+)?\b`)
var patternUser = regexp.MustCompile(`(?i)(password for (?:invalid user )?|user=|user )(\S+)`)

type Pattern struct {
	ID          string   `json:"id"`
	Template    string   `json:"template"`
	Application string   `json:"application"`
	Count       int      `json:"count"`
	RarityBits  float64  `json:"rarity_bits"`
	EventIDs    []string `json:"event_ids"`
	Timeline    []int    `json:"timeline"`
}

func Fingerprint(message string) string {
	// Bound regular expression work even for oversized backend messages.
	if len(message) > 8192 {
		message = message[:8192]
	}
	message = patternUser.ReplaceAllString(message, "${1}<*>")
	return strings.Join(strings.Fields(patternVariables.ReplaceAllString(message, "<*>")), " ")
}

func GroupPatterns(events []Event, from, to time.Time) []Pattern {
	groups := map[string]*Pattern{}
	seen := map[string]bool{}
	for _, e := range events {
		if seen[e.EventID] {
			continue
		}
		seen[e.EventID] = true
		template := Fingerprint(e.Message)
		sum := sha256.Sum256([]byte(e.SourceType + "\x00" + e.Application + "\x00" + template))
		id := hex.EncodeToString(sum[:])
		p := groups[id]
		if p == nil {
			p = &Pattern{ID: id, Template: template, Application: e.Application, EventIDs: []string{}, Timeline: make([]int, 24)}
			groups[id] = p
		}
		p.Count++
		if len(p.EventIDs) < 5 {
			p.EventIDs = append(p.EventIDs, e.EventID)
		}
		if span := to.Sub(from); span > 0 {
			i := int(float64(e.Timestamp.Sub(from)) / float64(span) * 24)
			if i >= 0 && i < 24 {
				p.Timeline[i]++
			}
		}
	}
	patterns := make([]Pattern, 0, len(groups))
	for _, p := range groups {
		p.RarityBits = -math.Log2(float64(p.Count) / float64(len(seen)))
		patterns = append(patterns, *p)
	}
	sort.Slice(patterns, func(i, j int) bool {
		if patterns[i].Count != patterns[j].Count {
			return patterns[i].Count < patterns[j].Count
		}
		return patterns[i].ID < patterns[j].ID
	})
	return patterns
}
