package oncall

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func weekly() Rule {
	return Rule{SchemaVersion: 1, Frequency: "weekly", Timezone: "America/New_York", StartsOn: "2026-03-02", EndsOn: "2026-03-16", AnchorDate: "2026-03-02", IntervalWeeks: 1, Weekdays: []int{1}, StartTime: "08:30", EndTime: "17:00", AmbiguousTime: "reject", NonexistentTime: "reject", Exceptions: []Exception{}}
}

func TestWeeklyCalendarKeepsLocalHoursAcrossDSTAndRoundTrips(t *testing.T) {
	c, err := Compile(weekly())
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Occurrences) != 3 || c.Occurrences[0].StartsAt != "2026-03-02T13:30:00Z" || c.Occurrences[1].StartsAt != "2026-03-09T12:30:00Z" {
		t.Fatalf("local hours moved: %+v", c)
	}
	raw, _ := json.Marshal(c)
	loaded, err := Read(raw)
	if err != nil || loaded.SHA256 != c.SHA256 {
		t.Fatal(err)
	}
	loaded.Occurrences[0].EndsAt = "2026-03-02T23:00:00Z"
	raw, _ = json.Marshal(loaded)
	if _, err = Read(raw); err == nil {
		t.Fatal("tampered frozen occurrence accepted")
	}
}

func TestCalendarRequiresExplicitGapAndFoldDecisions(t *testing.T) {
	r := weekly()
	r.StartsOn = "2026-03-08"
	r.EndsOn = "2026-03-15"
	r.Weekdays = []int{7}
	r.StartTime = "02:30"
	r.EndTime = "04:00"
	if _, err := Compile(r); err == nil {
		t.Fatal("spring gap normalized silently")
	}
	r.NonexistentTime = "skip"
	c, err := Compile(r)
	if err != nil || len(c.Skipped) != 1 || c.Skipped[0].LocalDate != "2026-03-08" || len(c.Occurrences) != 1 {
		t.Fatalf("gap decision lost: %+v %v", c, err)
	}
	r.StartsOn = "2026-11-01"
	r.EndsOn = "2026-11-01"
	r.AnchorDate = "2026-10-26"
	r.StartTime = "01:30"
	r.EndTime = "02:30"
	if _, err := Compile(r); err == nil {
		t.Fatal("autumn fold resolved silently")
	}
	r.AmbiguousTime = "earlier"
	a, err := Compile(r)
	if err != nil {
		t.Fatal(err)
	}
	r.AmbiguousTime = "later"
	b, err := Compile(r)
	if err != nil {
		t.Fatal(err)
	}
	if a.Occurrences[0].StartsAt != "2026-11-01T05:30:00Z" || b.Occurrences[0].StartsAt != "2026-11-01T06:30:00Z" {
		t.Fatalf("incorrect fold: %+v %+v", a, b)
	}
}

func TestCalendarHandlesHalfHourTransitionsAndLocalDayDurations(t *testing.T) {
	r := weekly()
	r.Timezone = "Australia/Lord_Howe"
	r.StartsOn = "2026-04-05"
	r.EndsOn = r.StartsOn
	r.AnchorDate = "2026-03-30"
	r.Weekdays = []int{7}
	r.StartTime = "01:45"
	r.EndTime = "03:00"
	r.AmbiguousTime = "earlier"
	a, err := Compile(r)
	if err != nil {
		t.Fatal(err)
	}
	r.AmbiguousTime = "later"
	b, err := Compile(r)
	if err != nil {
		t.Fatal(err)
	}
	x, _ := time.Parse(time.RFC3339, a.Occurrences[0].StartsAt)
	y, _ := time.Parse(time.RFC3339, b.Occurrences[0].StartsAt)
	if y.Sub(x) != 30*time.Minute {
		t.Fatal("half-hour fold lost", a, b)
	}
	r.Timezone = "Europe/London"
	r.StartsOn = "2026-10-24"
	r.EndsOn = r.StartsOn
	r.AnchorDate = "2026-10-19"
	r.Weekdays = []int{6}
	r.StartTime = "09:00"
	r.EndTime = "09:00"
	r.EndsNextDay = true
	c, err := Compile(r)
	if err != nil {
		t.Fatal(err)
	}
	x, _ = time.Parse(time.RFC3339, c.Occurrences[0].StartsAt)
	y, _ = time.Parse(time.RFC3339, c.Occurrences[0].EndsAt)
	if y.Sub(x) != 25*time.Hour {
		t.Fatal("local 24-hour duty did not include fold", c)
	}
}

func TestCalendarAlternatingWeeksExceptionsAndOvernightBoundaries(t *testing.T) {
	r := weekly()
	r.Timezone = "Africa/Tripoli"
	r.IntervalWeeks = 2
	r.Weekdays = []int{2, 1}
	r.StartTime = "22:00"
	r.EndTime = "06:00"
	r.EndsNextDay = true
	r.Exceptions = []Exception{{Date: "2026-03-02", Action: "skip", Reason: "Holiday replacement duty"}, {Date: "2026-03-03", Action: "replace-hours", StartTime: "23:00", EndTime: "07:00", EndsNextDay: true, Reason: "Reviewed late handoff"}}
	c, err := Compile(r)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Occurrences) != 2 || len(c.Skipped) != 1 || !c.Occurrences[0].Exception || c.Occurrences[0].StartsAt != "2026-03-03T21:00:00Z" || c.Occurrences[0].EndsAt != "2026-03-04T05:00:00Z" || c.Occurrences[1].LocalDate != "2026-03-16" {
		t.Fatalf("bad rotation/exception: %+v", c)
	}
	r.Exceptions = append(r.Exceptions, Exception{Date: "2026-03-10", Action: "skip", Reason: "Off-cycle date"})
	if _, err = Compile(r); err == nil {
		t.Fatal("exception on unscheduled rotation accepted")
	}
	r.Exceptions = nil
	r.WeekOffset = 1
	c, err = Compile(r)
	if err != nil || len(c.Occurrences) != 2 || c.Occurrences[0].LocalDate != "2026-03-09" || c.Occurrences[1].LocalDate != "2026-03-10" {
		t.Fatal("other rotation week selected incorrectly", c, err)
	}
	r = weekly()
	r.Timezone = "UTC"
	r.Weekdays = []int{1, 2}
	r.StartTime = "23:00"
	r.EndTime = "02:00"
	r.EndsNextDay = true
	r.Exceptions = []Exception{{Date: "2026-03-03", Action: "replace-hours", StartTime: "01:00", EndTime: "02:00", Reason: "Invalid overlap"}}
	if _, err = Compile(r); err == nil {
		t.Fatal("overnight exception overlap accepted")
	}
}

func TestCalendarRejectsAmbiguousDefinitionsAndUnsafeBounds(t *testing.T) {
	raw, _ := json.Marshal(weekly())
	for _, input := range []string{string(raw) + " {}", strings.Replace(string(raw), `"frequency":"weekly"`, `"frequency":"weekly","frequency":"daily"`, 1), strings.Replace(string(raw), `"exceptions":[]`, `"unknown":1,"exceptions":[]`, 1), strings.Replace(string(raw), `"exceptions":[]`, `"exceptions":[{"date":"2026-03-02","date":"2026-03-09","action":"skip","reason":"Duplicate"}]`, 1), "null"} {
		parsed, err := Parse(input)
		if err == nil {
			_, err = Compile(parsed)
		}
		if err == nil {
			t.Fatal("ambiguous/invalid JSON accepted", input)
		}
	}
	cases := map[string]func(*Rule){"Local zone": func(r *Rule) { r.Timezone = "Local" }, "path": func(r *Rule) { r.Timezone = "../../etc/passwd" }, "duplicate day": func(r *Rule) { r.Weekdays = []int{1, 1} }, "unbounded": func(r *Rule) { r.EndsOn = "2027-03-03" }, "bad anchor": func(r *Rule) { r.AnchorDate = "2026-03-03" }, "missing DST": func(r *Rule) { r.AmbiguousTime = "" }, "long shift": func(r *Rule) { r.EndsNextDay = true; r.EndTime = "09:00" }, "all skipped": func(r *Rule) {
		r.EndsOn = r.StartsOn
		r.Exceptions = []Exception{{Date: r.StartsOn, Action: "skip", Reason: "No duty"}}
	}}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			r := weekly()
			change(&r)
			if _, err := Compile(r); err == nil {
				t.Fatal("invalid rule accepted")
			}
		})
	}
}

func TestCalendarNormalizesDefinitionOrderAndRejectsForgedOverlap(t *testing.T) {
	r := weekly()
	r.Weekdays = []int{2, 1}
	a, err := Compile(r)
	if err != nil {
		t.Fatal(err)
	}
	r.Weekdays = []int{1, 2}
	b, err := Compile(r)
	if err != nil {
		t.Fatal(err)
	}
	if a.SHA256 != b.SHA256 {
		t.Fatal("equivalent definition order changed digest")
	}
	b.Occurrences[1].StartsAt = b.Occurrences[0].StartsAt
	b.SHA256 = Digest(b)
	raw, _ := json.Marshal(b)
	if _, err = Read(raw); err == nil {
		t.Fatal("forged overlapping compiled data accepted")
	}
}
