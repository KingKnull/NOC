package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestDecoderStreamRejectsBadFramesWithoutPrivateErrorText(t *testing.T) {
	for _, raw := range [][]byte{{0}, {128}, {255, 255, 255, 255, 255, 255, 255, 255, 255, 255}, {1}, {3, 1, 2, 3}} {
		var output bytes.Buffer
		if err := run(bytes.NewReader(raw), &output, strings.Repeat("a", 64)); err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal("Malformed stream accepted", err)
		}
	}
}
func TestDecoderEmptyStreamIsNotAnUnknownFrame(t *testing.T) {
	var output bytes.Buffer
	if err := run(strings.NewReader(""), &output, strings.Repeat("a", 64)); err != nil || output.Len() != 0 {
		t.Fatal(err)
	}
	if err := run(strings.NewReader(""), &output, "wrong"); err == nil {
		t.Fatal("Unknown revision format accepted")
	}
}
