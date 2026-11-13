// Package oncall compiles bounded weekly local-time calendars to reviewed UTC
// occurrences. Dispatch uses the frozen result, independent of later tzdata.
package oncall

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"time"
	_ "time/tzdata"
)

const MaxOccurrences = 366

type Exception struct {
	Date        string `json:"date"`
	Action      string `json:"action"`
	StartTime   string `json:"start_time,omitempty"`
	EndTime     string `json:"end_time,omitempty"`
	EndsNextDay bool   `json:"ends_next_day,omitempty"`
	Reason      string `json:"reason"`
}

type Rule struct {
	SchemaVersion   int         `json:"schema_version"`
	Frequency       string      `json:"frequency"`
	Timezone        string      `json:"timezone"`
	StartsOn        string      `json:"starts_on"`
	EndsOn          string      `json:"ends_on"`
	AnchorDate      string      `json:"anchor_date"`
	IntervalWeeks   int         `json:"interval_weeks"`
	WeekOffset      int         `json:"week_offset"`
	Weekdays        []int       `json:"weekdays"`
	StartTime       string      `json:"start_time"`
	EndTime         string      `json:"end_time"`
	EndsNextDay     bool        `json:"ends_next_day"`
	AmbiguousTime   string      `json:"ambiguous_time"`
	NonexistentTime string      `json:"nonexistent_time"`
	Exceptions      []Exception `json:"exceptions"`
}

type Occurrence struct {
	LocalDate string `json:"local_date"`
	StartsAt  string `json:"starts_at"`
	EndsAt    string `json:"ends_at"`
	Exception bool   `json:"exception"`
}

type Skipped struct {
	LocalDate string `json:"local_date"`
	Reason    string `json:"reason"`
}

type Calendar struct {
	Rule        Rule         `json:"rule"`
	Occurrences []Occurrence `json:"occurrences"`
	Skipped     []Skipped    `json:"skipped"`
	SHA256      string       `json:"sha256"`
}

var zoneName = regexp.MustCompile(`^(UTC|[A-Za-z_+-]+(/[A-Za-z0-9_+-]+)+)$`)
var wallClock = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// Reject duplicate keys as well as unknown fields and concatenated JSON. A
// reviewed definition must have only one interpretation in every consumer.
func uniqueValue(d *json.Decoder) error {
	token, err := d.Token()
	if err != nil {
		return err
	}
	delim, container := token.(json.Delim)
	if !container {
		return nil
	}
	if delim != '{' && delim != '[' {
		return fmt.Errorf("invalid JSON container")
	}
	keys := map[string]bool{}
	for d.More() {
		if delim == '{' {
			key, err := d.Token()
			if err != nil {
				return err
			}
			name, ok := key.(string)
			if !ok || keys[name] {
				return fmt.Errorf("invalid duplicate JSON key")
			}
			keys[name] = true
		}
		if err := uniqueValue(d); err != nil {
			return err
		}
	}
	_, err = d.Token()
	return err
}

func Parse(raw string) (Rule, error) {
	var rule Rule
	if len(raw) == 0 || len(raw) > 16000 || strings.ContainsRune(raw, 0) {
		return rule, fmt.Errorf("invalid recurrence JSON length")
	}
	d := json.NewDecoder(strings.NewReader(raw))
	if err := uniqueValue(d); err != nil {
		return rule, fmt.Errorf("invalid recurrence JSON: %w", err)
	}
	if _, err := d.Token(); err != io.EOF {
		return rule, fmt.Errorf("invalid trailing recurrence JSON")
	}
	d = json.NewDecoder(strings.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&rule); err != nil {
		return rule, fmt.Errorf("invalid recurrence JSON: %w", err)
	}
	return rule, nil
}

func date(raw string) (time.Time, error) {
	t, err := time.Parse("2006-01-02", raw)
	if err != nil || t.Format("2006-01-02") != raw || t.Year() < 1970 || t.Year() > 9998 {
		return time.Time{}, fmt.Errorf("invalid calendar date")
	}
	return t, nil
}

// Resolve a wall time by discovering nearby offset periods, then testing each
// inverse mapping. time.Date alone silently normalizes gaps and chooses folds.
func resolve(day time.Time, clock string, loc *time.Location, ambiguous string) (time.Time, bool, error) {
	if !wallClock.MatchString(clock) {
		return time.Time{}, false, fmt.Errorf("invalid local time; use HH:MM")
	}
	wall, _ := time.Parse("2006-01-02 15:04", day.Format("2006-01-02")+" "+clock)
	probe, stop := wall.Add(-48*time.Hour), wall.Add(48*time.Hour)
	offsets := map[int]bool{}
	for !probe.After(stop) {
		z := probe.In(loc)
		_, offset := z.Zone()
		offsets[offset] = true
		_, end := z.ZoneBounds()
		if end.IsZero() || end.After(stop) {
			break
		}
		if !end.After(probe) {
			return time.Time{}, false, fmt.Errorf("invalid timezone transition")
		}
		probe = end
	}
	matches := []time.Time{}
	for offset := range offsets {
		candidate := wall.Add(-time.Duration(offset) * time.Second)
		if candidate.In(loc).Format("2006-01-02 15:04") == wall.Format("2006-01-02 15:04") {
			matches = append(matches, candidate)
		}
	}
	sort.Slice(matches, func(i, j int) bool { return matches[i].Before(matches[j]) })
	if len(matches) == 0 {
		return time.Time{}, true, nil
	}
	if len(matches) > 1 {
		switch ambiguous {
		case "earlier":
			return matches[0], false, nil
		case "later":
			return matches[len(matches)-1], false, nil
		default:
			return time.Time{}, false, fmt.Errorf("invalid ambiguous local time on %s; choose earlier/later or change the rule", day.Format("2006-01-02"))
		}
	}
	return matches[0], false, nil
}

func Digest(c Calendar) string {
	c.SHA256 = ""
	raw, _ := json.Marshal(c)
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:])
}

func Compile(rule Rule) (Calendar, error) {
	var out Calendar
	if rule.SchemaVersion != 1 || rule.Frequency != "weekly" || len(rule.Timezone) > 128 || !zoneName.MatchString(rule.Timezone) || rule.IntervalWeeks < 1 || rule.IntervalWeeks > 8 || rule.WeekOffset < 0 || rule.WeekOffset >= rule.IntervalWeeks || len(rule.Weekdays) < 1 || len(rule.Weekdays) > 7 || len(rule.Exceptions) > MaxOccurrences {
		return out, fmt.Errorf("invalid weekly recurrence definition")
	}
	if (rule.AmbiguousTime != "reject" && rule.AmbiguousTime != "earlier" && rule.AmbiguousTime != "later") || (rule.NonexistentTime != "reject" && rule.NonexistentTime != "skip") {
		return out, fmt.Errorf("invalid recurrence DST policy")
	}
	if !wallClock.MatchString(rule.StartTime) || !wallClock.MatchString(rule.EndTime) || (!rule.EndsNextDay && rule.EndTime <= rule.StartTime) || (rule.EndsNextDay && rule.EndTime > rule.StartTime) {
		return out, fmt.Errorf("invalid recurrence hours; each shift must span at most one local day")
	}
	first, e1 := date(rule.StartsOn)
	last, e2 := date(rule.EndsOn)
	anchor, e3 := date(rule.AnchorDate)
	if e1 != nil || e2 != nil || e3 != nil || last.Before(first) || last.Sub(first) > 365*24*time.Hour || anchor.After(first) || first.Sub(anchor) > 366*24*time.Hour || anchor.Weekday() != time.Monday {
		return out, fmt.Errorf("invalid recurrence dates; Monday anchor and at most 366 start dates are required")
	}
	loc, err := time.LoadLocation(rule.Timezone)
	if err != nil {
		return out, fmt.Errorf("invalid IANA timezone")
	}
	days := map[int]bool{}
	rule.Weekdays = append([]int(nil), rule.Weekdays...)
	for _, weekday := range rule.Weekdays {
		if weekday < 1 || weekday > 7 || days[weekday] {
			return out, fmt.Errorf("invalid repeated weekday")
		}
		days[weekday] = true
	}
	sort.Ints(rule.Weekdays)
	rule.Exceptions = append([]Exception{}, rule.Exceptions...)
	sort.Slice(rule.Exceptions, func(i, j int) bool { return rule.Exceptions[i].Date < rule.Exceptions[j].Date })
	exceptions := map[string]Exception{}
	for _, exception := range rule.Exceptions {
		day, err := date(exception.Date)
		weekday := (int(day.Weekday())+6)%7 + 1
		if err != nil || day.Before(first) || day.After(last) || !days[weekday] || int(day.Sub(anchor)/(7*24*time.Hour))%rule.IntervalWeeks != rule.WeekOffset || exceptions[exception.Date].Date != "" || len(strings.TrimSpace(exception.Reason)) == 0 || len(exception.Reason) > 1000 || strings.ContainsRune(exception.Reason, 0) {
			return out, fmt.Errorf("invalid recurrence exception; select a unique scheduled date and provide a reason")
		}
		if exception.Action == "skip" {
			if exception.StartTime != "" || exception.EndTime != "" || exception.EndsNextDay {
				return out, fmt.Errorf("invalid skipped-date hours")
			}
		} else if exception.Action == "replace-hours" {
			if !wallClock.MatchString(exception.StartTime) || !wallClock.MatchString(exception.EndTime) || (!exception.EndsNextDay && exception.EndTime <= exception.StartTime) || (exception.EndsNextDay && exception.EndTime > exception.StartTime) {
				return out, fmt.Errorf("invalid exception hours")
			}
		} else {
			return out, fmt.Errorf("invalid recurrence exception action")
		}
		exceptions[exception.Date] = exception
	}
	out = Calendar{Rule: rule, Occurrences: []Occurrence{}, Skipped: []Skipped{}}
	for day := first; !day.After(last); day = day.AddDate(0, 0, 1) {
		weekday := (int(day.Weekday())+6)%7 + 1
		if !days[weekday] || int(day.Sub(anchor)/(7*24*time.Hour))%rule.IntervalWeeks != rule.WeekOffset {
			continue
		}
		localDate := day.Format("2006-01-02")
		exception, changed := exceptions[localDate]
		if changed && exception.Action == "skip" {
			out.Skipped = append(out.Skipped, Skipped{LocalDate: localDate, Reason: "reviewed_exception"})
			continue
		}
		startClock, endClock, next := rule.StartTime, rule.EndTime, rule.EndsNextDay
		if changed {
			startClock, endClock, next = exception.StartTime, exception.EndTime, exception.EndsNextDay
		}
		endDay := day
		if next {
			endDay = day.AddDate(0, 0, 1)
		}
		start, startMissing, err := resolve(day, startClock, loc, rule.AmbiguousTime)
		if err != nil {
			return Calendar{}, err
		}
		end, endMissing, err := resolve(endDay, endClock, loc, rule.AmbiguousTime)
		if err != nil {
			return Calendar{}, err
		}
		if startMissing || endMissing {
			if rule.NonexistentTime == "reject" {
				return Calendar{}, fmt.Errorf("invalid nonexistent local time on %s; change the hours or explicitly skip", localDate)
			}
			out.Skipped = append(out.Skipped, Skipped{LocalDate: localDate, Reason: "nonexistent_local_time"})
			continue
		}
		if !end.After(start) || end.Sub(start) > 26*time.Hour {
			return Calendar{}, fmt.Errorf("invalid resolved shift duration on %s", localDate)
		}
		out.Occurrences = append(out.Occurrences, Occurrence{LocalDate: localDate, StartsAt: start.UTC().Format(time.RFC3339), EndsAt: end.UTC().Format(time.RFC3339), Exception: changed})
	}
	if len(out.Occurrences) == 0 {
		return Calendar{}, fmt.Errorf("invalid recurrence; no non-skipped coverage")
	}
	sort.Slice(out.Occurrences, func(i, j int) bool { return out.Occurrences[i].StartsAt < out.Occurrences[j].StartsAt })
	for i := 1; i < len(out.Occurrences); i++ {
		if out.Occurrences[i].StartsAt < out.Occurrences[i-1].EndsAt {
			return Calendar{}, fmt.Errorf("invalid recurrence; resolved occurrences overlap")
		}
	}
	out.SHA256 = Digest(out)
	return out, nil
}

// Read validates the frozen representation without consulting current tzdata.
// Approval recompiles and compares it; dispatch retains the reviewed instants.
func Read(raw []byte) (Calendar, error) {
	var out Calendar
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&out); err != nil {
		return out, fmt.Errorf("invalid compiled calendar")
	}
	if d.Decode(new(any)) != io.EOF || len(out.Occurrences) == 0 || len(out.Occurrences) > MaxOccurrences || len(out.Skipped) > MaxOccurrences || out.SHA256 == "" || Digest(out) != out.SHA256 {
		return out, fmt.Errorf("invalid compiled calendar fingerprint")
	}
	var previous time.Time
	for _, occurrence := range out.Occurrences {
		start, e1 := time.Parse(time.RFC3339, occurrence.StartsAt)
		end, e2 := time.Parse(time.RFC3339, occurrence.EndsAt)
		if e1 != nil || e2 != nil || !end.After(start) || end.Sub(start) > 26*time.Hour || (!previous.IsZero() && start.Before(previous)) {
			return out, fmt.Errorf("invalid compiled occurrence")
		}
		previous = end
	}
	return out, nil
}
