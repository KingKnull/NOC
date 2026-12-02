package platform

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"net/http"
	"strings"
)

const collectorWireLimit = 256 * 1024

// Wire and decoded bounds are independent. Capacity accounts actual wire bytes;
// validation/normalization still consumes the original bounded JSON shape.
func readCollectorWireBody(r *http.Request) ([]byte, int, error) {
	bad := errors.New("invalid bounded metric content encoding")
	if len(r.Header.Values("Content-Encoding")) > 1 {
		return nil, 0, bad
	}
	encoding := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Encoding")))
	if encoding != "" && encoding != "identity" && encoding != "gzip" {
		return nil, 0, bad
	}
	wire, err := io.ReadAll(io.LimitReader(r.Body, collectorWireLimit+1))
	if err != nil || len(wire) > collectorWireLimit {
		return nil, len(wire), bad
	}
	if encoding != "gzip" {
		return wire, len(wire), nil
	}
	compressed := bytes.NewReader(wire)
	reader, err := gzip.NewReader(compressed)
	if err != nil {
		return nil, len(wire), bad
	}
	reader.Multistream(false)
	payload, err := io.ReadAll(io.LimitReader(reader, collectorWireLimit+1))
	closeErr := reader.Close()
	if err != nil || closeErr != nil || len(payload) > collectorWireLimit || compressed.Len() != 0 {
		return nil, len(wire), bad
	}
	return payload, len(wire), nil
}
