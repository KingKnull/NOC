package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMonitoringLoopRetryPreservesOriginalWireBytes(t *testing.T) {
	raw := json.RawMessage("{ \"metrics\" : [ ] }\n")
	received := make(chan []byte, 1)
	api := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		received <- body
		w.WriteHeader(204)
	}))
	defer api.Close()
	client := api.Client()
	defer client.CloseIdleConnections()
	monitoringLoopCall(t, context.Background(), client, api.URL, monitoringLoopActor{}, "POST", "/telegraf", raw, 0, "", 204)
	if !bytes.Equal(raw, <-received) {
		t.Fatal("retry changed the serialized bytes used for admission and evidence")
	}
}

func TestLinuxCollectorReplayRequiresEveryOriginalMetricAndSourceClock(t *testing.T) {
	metric := TelegrafMetric{Name: "cpu", Timestamp: 1000000000, Tags: map[string]string{"cpu": "cpu-total"}, Fields: map[string]json.RawMessage{"usage_idle": json.RawMessage("72.5")}}
	original := Marshal(TelegrafBatch{Metrics: []TelegrafMetric{metric, metric}})
	frame := func(metrics ...TelegrafMetric) Object {
		return Object{"http_status": 204, "batch_json": string(Marshal(TelegrafBatch{Metrics: metrics}))}
	}
	if !linuxCollectorContains(original, []Object{frame(metric), frame(metric)}) {
		t.Fatal("complete at-least-once metric replay rejected")
	}
	if linuxCollectorContains(original, []Object{frame(metric)}) {
		t.Fatal("one copy concealed a missing original metric")
	}
	changed := metric
	changed.Timestamp++
	if linuxCollectorContains(original, []Object{frame(metric, changed)}) {
		t.Fatal("a changed source timestamp substituted for an original")
	}
	changed = metric
	changed.Fields = map[string]json.RawMessage{"usage_idle": json.RawMessage("71.5")}
	if linuxCollectorContains(original, []Object{frame(metric, changed)}) {
		t.Fatal("changed values substituted for the original measurements")
	}
}

func TestLinuxCollectorStoredSamplesRequireExactScopeAndClocksWithBoundedPrecision(t *testing.T) {
	labels := map[string]string{"__name__": "telegraf_cpu_usage_idle", "connector_id": "original"}
	expected := []TelemetrySample{{Metric: labels, Values: []float64{72.555555555555}, Timestamps: []int64{1000}}}
	good := []TelemetrySample{{Metric: labels, Values: []float64{72.55555555556}, Timestamps: []int64{1000}}}
	if !linuxCollectorStored(expected, good) {
		t.Fatal("bounded decimal representation rejected")
	}
	for _, sample := range []TelemetrySample{
		{Metric: labels, Values: []float64{72.5}, Timestamps: []int64{1000}},
		{Metric: labels, Values: []float64{72.55555555556}, Timestamps: []int64{1001}},
		{Metric: map[string]string{"__name__": "telegraf_cpu_usage_idle", "connector_id": "another"}, Values: []float64{72.55555555556}, Timestamps: []int64{1000}},
		{Metric: labels, Values: []float64{math.NaN()}, Timestamps: []int64{1000}},
		{Metric: labels, Values: []float64{math.Inf(1)}, Timestamps: []int64{1000}},
		{Metric: labels, Values: []float64{72.55555555556}},
	} {
		if linuxCollectorStored(expected, []TelemetrySample{sample}) {
			t.Fatal("missing, unrelated, nonfinite or changed evidence accepted")
		}
	}
	if linuxCollectorStored(nil, good) {
		t.Fatal("empty expectations established successful delivery")
	}
}
