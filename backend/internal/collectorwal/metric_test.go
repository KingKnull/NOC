package collectorwal

import (
	"bytes"
	"encoding/gob"
	"math"
	"strings"
	"testing"
	"time"
)

func encoded(t *testing.T, m *wireMetric, tracking uint64) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(serializedMetric{M: m, TID: tracking}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
func sample() *wireMetric {
	return &wireMetric{MetricName: "cpu", MetricTime: time.Unix(1794510000, 123), MetricType: 3,
		MetricTags:   []*wireTag{{Key: "noc_config_revision", Value: strings.Repeat("a", 64)}},
		MetricFields: []*wireField{{Key: "usage_idle", Value: 75.25}, {Key: "count", Value: int64(-1)}, {Key: "unsigned", Value: uint64(math.MaxUint64)}, {Key: "ready", Value: true}, {Key: "text", Value: "evidence"}}}
}
func TestNativeMetricPreservesScalarTypesAndNanoseconds(t *testing.T) {
	m := sample()
	result, err := Decode(encoded(t, m, 0), strings.Repeat("a", 64))
	if err != nil {
		t.Fatal(err)
	}
	if result.Timestamp != m.MetricTime.UnixNano() || result.Fields["count"] != int64(-1) || result.Fields["unsigned"] != uint64(math.MaxUint64) || result.Fields["usage_idle"] != 75.25 || result.Fields["ready"] != true || result.Fields["text"] != "evidence" {
		t.Fatal("Native values changed", result)
	}
}
func TestNativeMetricRejectsIncompleteOrChangedWireData(t *testing.T) {
	revision := strings.Repeat("a", 64)
	raw := encoded(t, sample(), 0)
	for _, data := range [][]byte{nil, []byte("private-invalid-body"), raw[:len(raw)-1], append(append([]byte{}, raw...), 1), make([]byte, MaxRecordBytes+1), encoded(t, sample(), 1)} {
		if _, err := Decode(data, revision); err == nil {
			t.Fatal("Invalid/incomplete native data accepted")
		}
	}
	if _, err := Decode(raw, strings.Repeat("b", 64)); err == nil {
		t.Fatal("Retagged revision accepted")
	}
}
func TestNativeMetricRejectsUnsupportedShapesWithoutDroppingFields(t *testing.T) {
	cases := []func(*wireMetric){
		func(m *wireMetric) { m.MetricTags = append(m.MetricTags, m.MetricTags[0]) },
		func(m *wireMetric) { m.MetricFields = append(m.MetricFields, m.MetricFields[0]) },
		func(m *wireMetric) { m.MetricFields[0].Value = math.NaN() },
		func(m *wireMetric) { m.MetricFields[0].Value = math.Inf(1) },
		func(m *wireMetric) { m.MetricName = "\xff" },
		func(m *wireMetric) { m.MetricTags[0].Value = "\xff" },
		func(m *wireMetric) { m.MetricFields[0].Value = "\xff" },
		func(m *wireMetric) { m.MetricFields[0].Value = []byte("unsupported") },
		func(m *wireMetric) { m.MetricTime = time.Time{} },
		func(m *wireMetric) { m.MetricFields = nil },
		func(m *wireMetric) { m.MetricType = 6 },
	}
	for i, change := range cases {
		m := sample()
		change(m)
		if _, err := Decode(encoded(t, m, 0), strings.Repeat("a", 64)); err == nil {
			t.Fatalf("Unsupported shape %d accepted", i)
		}
	}
}
