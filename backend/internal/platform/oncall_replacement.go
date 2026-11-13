package platform

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Routing identity excludes activation metadata: a planned cutover can change
// effective duty without replacing the original identity of an attempted page.
func dutyDefinitionHash(o Object) string {
	core := Object{"calendar": o["calendar"]}
	for _, key := range []string{"id", "site", "primary_id", "secondary_id", "starts_at", "ends_at"} {
		core[key] = Str(o, key)
	}
	return HashToken(string(Marshal(Clone(core))))
}

func dutyBindingVersion(o Object) int64 {
	if version := Num(o, "routing_binding_version"); version > 0 {
		return version
	}
	return Num(o, "version")
}

func dutyBindingValid(o Object) bool {
	version, hash := Num(o, "routing_binding_version"), Str(o, "routing_definition_sha256")
	if version == 0 && hash == "" {
		return true
	}
	return version > 0 && version <= Num(o, "version") && hash == dutyDefinitionHash(o)
}

func dutyIntentBindingMatches(policy, notice Object) bool {
	if !dutyBindingValid(policy) {
		return false
	}
	if captured := Num(notice, "schedule_binding_version"); captured > 0 {
		return captured == dutyBindingVersion(policy) && Str(notice, "schedule_definition_sha256") == dutyDefinitionHash(policy)
	}
	// A legacy intent can retain its original exact version through a cutover
	// metadata update only when that original definition/version was frozen.
	return Num(notice, "schedule_version") == Num(policy, "version") ||
		(Num(policy, "routing_binding_version") > 0 && Num(notice, "schedule_version") == Num(policy, "routing_binding_version"))
}

func freezeDutyBinding(o Object) error {
	if !dutyBindingValid(o) {
		return ErrConflict
	}
	if Num(o, "routing_binding_version") == 0 {
		o["routing_binding_version"] = Num(o, "version")
		o["routing_definition_sha256"] = dutyDefinitionHash(o)
	}
	return nil
}

func mergeDuty(windows []dutyWindow) []dutyWindow {
	out := []dutyWindow{}
	for _, window := range windows {
		window.localDate = ""
		if len(out) > 0 && !window.start.After(out[len(out)-1].end) {
			if window.end.After(out[len(out)-1].end) {
				out[len(out)-1].end = window.end
			}
		} else {
			out = append(out, window)
		}
	}
	return out
}

func subtractDuty(a, b []dutyWindow) []dutyWindow {
	a, b = mergeDuty(a), mergeDuty(b)
	out := []dutyWindow{}
	for _, source := range a {
		cursor := source.start
		for _, target := range b {
			if !target.end.After(cursor) {
				continue
			}
			if !target.start.Before(source.end) {
				break
			}
			if target.start.After(cursor) {
				out = append(out, dutyWindow{start: cursor, end: target.start})
			}
			if target.end.After(cursor) {
				cursor = target.end
			}
			if !cursor.Before(source.end) {
				break
			}
		}
		if cursor.Before(source.end) {
			out = append(out, dutyWindow{start: cursor, end: source.end})
		}
	}
	return out
}

func dutyIntervals(windows []dutyWindow) ([]Object, int64) {
	out := []Object{}
	var seconds int64
	for _, window := range windows {
		out = append(out, Object{"starts_at": Stamp(window.start), "ends_at": Stamp(window.end)})
		seconds += int64((window.end.Sub(window.start) + time.Second - 1) / time.Second)
	}
	return out, seconds
}

func replacementPart(o Object) Object {
	part, _ := o["replacement_review"].(map[string]any)
	if part != nil {
		return Object(part)
	}
	partObject, _ := o["replacement_review"].(Object)
	return partObject
}

func dutyReviewHash(review Object) string {
	copy := Clone(review)
	delete(copy, "sha256")
	return HashToken(string(Marshal(copy)))
}

func replacementReview(source, target Object) (Object, error) {
	cutover, err := time.Parse(time.RFC3339, Str(target, "cutover_at"))
	if err != nil {
		return nil, ErrConflict
	}
	old, err := coordinationWindows(source)
	if err != nil {
		return nil, ErrConflict
	}
	next, err := coordinationWindows(target)
	if err != nil {
		return nil, ErrConflict
	}
	old, next = clipDuty(old, cutover, time.Time{}), clipDuty(next, cutover, time.Time{})
	if len(next) == 0 {
		return nil, fmt.Errorf("invalid replacement; no duty occurrence after cutover")
	}
	lost, lostSeconds := dutyIntervals(subtractDuty(old, next))
	gained, gainedSeconds := dutyIntervals(subtractDuty(next, old))
	if len(lost) > 732 || len(gained) > 732 {
		return nil, errCalendarLimit
	}
	review := Object{"schema_version": 1, "scope": "approved_source_duty_replacement", "source_id": Str(source, "id"), "source_version": Num(source, "version"), "source_name": Str(source, "name"), "source_primary_id": Str(source, "primary_id"), "source_secondary_id": Str(source, "secondary_id"), "source_primary_name": Str(source, "primary_name"), "source_secondary_name": Str(source, "secondary_name"), "source_definition_sha256": dutyDefinitionHash(source), "replacement_id": Str(target, "id"), "replacement_definition_sha256": dutyDefinitionHash(target), "cutover_at": Stamp(cutover), "lost_coverage": lost, "gained_coverage": gained, "lost_seconds": lostSeconds, "gained_seconds": gainedSeconds, "preserves_source_coverage": len(lost) == 0}
	review["sha256"] = dutyReviewHash(review)
	return review, nil
}

func (t *Tx) replacementSource(ctx context.Context, m Membership, target Object, requireVersion bool) (Object, error) {
	source, err := t.Get(ctx, "oncall_schedules", Str(target, "replaces_id"))
	if err != nil {
		return nil, err
	}
	if !visible(m, source) || Str(source, "site") != Str(target, "site") || Str(source, "id") == Str(target, "id") {
		return nil, ErrNotFound
	}
	if requireVersion && (Num(source, "version") != Num(target, "replaces_version") || Str(source, "state") != "approved" || Str(source, "active_until") != "" || Str(source, "replaced_by_id") != "") {
		return nil, ErrConflict
	}
	if !dutyBindingValid(source) {
		return nil, ErrConflict
	}
	return source, nil
}

func (t *Tx) prepareDutyReplacement(ctx context.Context, m Membership, o Object) error {
	present := 0
	for _, key := range []string{"replaces_id", "replaces_version", "cutover_at"} {
		if _, exists := o[key]; exists {
			present++
		}
	}
	if present == 0 {
		return nil
	}
	if present != 3 || required(o, "replaces_id", "replaces_version", "cutover_at") != nil {
		return fmt.Errorf("invalid replacement; source, version and cutover are required")
	}
	version, err := strconv.ParseInt(Str(o, "replaces_version"), 10, 64)
	if err != nil || version < 1 {
		return fmt.Errorf("invalid replacement source version")
	}
	cutover, err := time.Parse(time.RFC3339, Str(o, "cutover_at"))
	if err != nil || cutover.Before(t.now) || cutover.After(t.now.Add(366*24*time.Hour)) {
		return fmt.Errorf("invalid future replacement cutover")
	}
	o["replaces_version"] = version
	o["cutover_at"], o["active_from"] = Stamp(cutover), Stamp(cutover)
	source, err := t.replacementSource(ctx, m, o, true)
	if err != nil {
		return err
	}
	if from, _, err := dutyActivationBounds(source); err != nil || (!from.IsZero() && cutover.Before(from)) {
		return ErrConflict
	}
	review, err := replacementReview(source, o)
	if err != nil {
		return err
	}
	o["replacement_review"] = review
	return nil
}

func (t *Tx) approveDutyReplacement(ctx context.Context, p Principal, m Membership, o, body Object) error {
	if Str(o, "requester_id") == p.ID {
		return ErrSeparation
	}
	if Str(o, "state") != "requested" {
		return ErrConflict
	}
	source, err := t.replacementSource(ctx, m, o, true)
	if err != nil {
		return err
	}
	cutover, err := time.Parse(time.RFC3339, Str(o, "cutover_at"))
	if err != nil || cutover.Before(t.now) || Str(o, "active_from") != Stamp(cutover) {
		return ErrConflict
	}
	review, err := replacementReview(source, o)
	if err != nil {
		return err
	}
	stored := replacementPart(o)
	if Str(stored, "sha256") != dutyReviewHash(stored) || Str(review, "sha256") != Str(stored, "sha256") {
		return ErrConflict
	}
	if Str(body, "replacement_review_sha256") != Str(review, "sha256") {
		return fmt.Errorf("invalid replacement review fingerprint; review the stored coverage change")
	}
	if review["preserves_source_coverage"] != true && strings.TrimSpace(Str(body, "gap_acceptance")) == "" {
		return fmt.Errorf("explicit gap_acceptance reason is required for lost source coverage")
	}
	if len(Str(body, "gap_acceptance")) > 4000 || strings.ContainsRune(Str(body, "gap_acceptance"), 0) {
		return fmt.Errorf("invalid gap acceptance reason")
	}
	if err = t.approveCoordinationExcept(ctx, "oncall_schedules", o, Str(source, "id")); err != nil {
		return err
	}
	if err = freezeDutyBinding(source); err != nil {
		return err
	}
	sourceVersion := Num(source, "version")
	source["active_until"] = Stamp(cutover)
	source["replaced_by_id"] = Str(o, "id")
	source["replacement_approved_at"], source["replacement_approver_id"] = Stamp(t.now), p.ID
	if err = t.Put(ctx, "oncall_schedules", source, sourceVersion); err != nil {
		return err
	}
	o["replacement_source_approval_version"] = sourceVersion + 1
	o["replacement_gap_acceptance"] = Str(body, "gap_acceptance")
	if err = t.Audit(ctx, p.Name, "oncall.replacement_scheduled", Str(source, "id"), Object{"replacement_id": Str(o, "id"), "source_before_version": sourceVersion, "source_after_version": sourceVersion + 1, "cutover_at": Stamp(cutover), "review_sha256": Str(review, "sha256"), "lost_seconds": Num(review, "lost_seconds"), "gained_seconds": Num(review, "gained_seconds"), "gap_acceptance": Str(body, "gap_acceptance")}); err != nil {
		return err
	}
	return t.Change(ctx, "oncall_schedules", Str(source, "id"), Str(source, "site"))
}

func (t *Tx) withdrawDutyReplacement(ctx context.Context, p Principal, m Membership, o Object) error {
	if Str(o, "state") != "approved" || Str(o, "replaces_id") == "" {
		return nil
	}
	cutover, err := time.Parse(time.RFC3339, Str(o, "cutover_at"))
	if err != nil {
		return ErrConflict
	}
	if !t.now.Before(cutover) {
		return nil
	}
	source, err := t.replacementSource(ctx, m, o, false)
	if err != nil {
		return err
	}
	if Str(source, "state") == "cancelled" {
		o["replacement_withdrawal"] = Object{"source_restored": false, "at": Stamp(t.now), "reason": "source_already_cancelled"}
		return nil
	}
	if Str(source, "state") != "approved" || Num(source, "version") != Num(o, "replacement_source_approval_version") || Str(source, "replaced_by_id") != Str(o, "id") || Str(source, "active_until") != Stamp(cutover) {
		return ErrConflict
	}
	version := Num(source, "version")
	for _, key := range []string{"active_until", "replaced_by_id", "replacement_approved_at", "replacement_approver_id"} {
		delete(source, key)
	}
	if err = t.Put(ctx, "oncall_schedules", source, version); err != nil {
		return err
	}
	o["replacement_withdrawal"] = Object{"source_restored": true, "source_version": version + 1, "at": Stamp(t.now)}
	if err = t.Audit(ctx, p.Name, "oncall.replacement_withdrawn", Str(source, "id"), Object{"replacement_id": Str(o, "id"), "source_before_version": version, "source_after_version": version + 1, "original_duty_restored": true, "cutover_at": Stamp(cutover)}); err != nil {
		return err
	}
	return t.Change(ctx, "oncall_schedules", Str(source, "id"), Str(source, "site"))
}
