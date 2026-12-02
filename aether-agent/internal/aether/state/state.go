// Package state stores local installation identity and bounded lifecycle evidence.
// A producer UUID is not an enrolled or authorized NOC agent identity.
package state

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
)

var ErrInUse = errors.New("state directory already has an active runtime")

var uuidPattern = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$`)

const maxRecordBytes = 256 * 1024

type Store struct {
	root *os.Root
}

type Producer struct {
	SchemaVersion int    `json:"schema_version"`
	ProducerID    string `json:"producer_id"`
}

// Open opens an owned private directory. It never repairs unsafe permissions.
func Open(path string, create bool) (*Store, error) {
	if err := platformSupported(); err != nil {
		return nil, err
	}
	if path == "" {
		return nil, errors.New("explicit state directory is required")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	// Refuse symlink components, including existing parents, before creation.
	for p := abs; ; p = filepath.Dir(p) {
		info, e := os.Lstat(p)
		if e == nil && (!info.IsDir() || info.Mode()&os.ModeSymlink != 0) {
			return nil, errors.New("state path must contain only real directories")
		}
		if e != nil && !os.IsNotExist(e) {
			return nil, e
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	if create {
		if err = os.MkdirAll(abs, 0700); err != nil {
			return nil, err
		}
	}
	before, err := os.Lstat(abs)
	if err != nil {
		return nil, err
	}
	if !before.IsDir() || before.Mode().Perm() != 0700 || !owned(before) {
		return nil, errors.New("state directory must be owned by the current user with mode 0700")
	}
	root, err := os.OpenRoot(abs)
	if err != nil {
		return nil, err
	}
	after, err := root.Stat(".")
	if err != nil || !os.SameFile(before, after) {
		root.Close()
		return nil, errors.New("state directory changed while opening")
	}
	return &Store{root: root}, nil
}

func (s *Store) Close() error { return s.root.Close() }

func (s *Store) read(name string, out any) error {
	before, err := s.root.Lstat(name)
	if err != nil {
		return err
	}
	if !safeFile(before) {
		return errors.New("state record must be a private owned regular file")
	}
	f, err := s.root.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	after, err := f.Stat()
	if err != nil || !safeFile(after) || !os.SameFile(before, after) {
		return errors.New("state record changed while opening")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxRecordBytes+1))
	if err != nil || len(data) > maxRecordBytes {
		return errors.New("state record exceeds read budget")
	}
	return decode(data, out)
}

func decode(data []byte, out any) error {
	// Reject duplicate object keys as well as unknown fields/trailing JSON.
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return errors.New("invalid state record")
	}
	scanner := json.NewDecoder(bytes.NewReader(data))
	if err := scanValue(scanner, 0); err != nil {
		return err
	}
	if _, err := scanner.Token(); err != io.EOF {
		return errors.New("invalid trailing state data")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		return errors.New("invalid state record")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return errors.New("invalid trailing state data")
	}
	return nil
}

func scanValue(decoder *json.Decoder, depth int) error {
	if depth > 32 {
		return errors.New("state record nesting exceeds budget")
	}
	token, err := decoder.Token()
	if err != nil {
		return errors.New("invalid state JSON")
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	if delim != '{' && delim != '[' {
		return errors.New("invalid state JSON delimiter")
	}
	seen := map[string]bool{}
	for decoder.More() {
		if delim == '{' {
			token, err = decoder.Token()
			key, valid := token.(string)
			if err != nil || !valid || seen[key] {
				return errors.New("invalid or duplicate state JSON key")
			}
			seen[key] = true
		}
		if err = scanValue(decoder, depth+1); err != nil {
			return err
		}
	}
	end, err := decoder.Token()
	if err != nil || delim == '{' && end != json.Delim('}') || delim == '[' && end != json.Delim(']') {
		return errors.New("invalid state JSON end")
	}
	return nil
}

func (s *Store) ReadProducer() (Producer, error) {
	var producer Producer
	err := s.read("producer.json", &producer)
	if err == nil {
		if producer.SchemaVersion != 1 || !uuidPattern.MatchString(producer.ProducerID) {
			return Producer{}, errors.New("invalid producer identity; preserve for reviewed recovery")
		}
		return producer, nil
	}
	return Producer{}, err
}

func (s *Store) Producer() (Producer, error) {
	producer, err := s.ReadProducer()
	if err == nil {
		return producer, nil
	}
	if !os.IsNotExist(err) {
		return Producer{}, err
	}
	identifier, err := randomID()
	if err != nil {
		return Producer{}, err
	}
	producer = Producer{SchemaVersion: 1, ProducerID: identifier}
	data, err := json.Marshal(producer)
	if err != nil {
		return Producer{}, err
	}
	name, err := s.stage(data)
	if err != nil {
		return Producer{}, err
	}
	defer s.root.Remove(name)
	// Link publishes complete bytes atomically without replacing another creator.
	if err = s.root.Link(name, "producer.json"); err != nil {
		if os.IsExist(err) {
			return s.Producer()
		}
		return Producer{}, err
	}
	// Never retain the temporary publication link as another identity file.
	if err = s.root.Remove(name); err != nil {
		return Producer{}, err
	}
	if err = s.sync(); err != nil {
		return Producer{}, err
	}
	return producer, nil
}

func randomID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	raw[6] = raw[6]&0x0f | 0x40
	raw[8] = raw[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", raw[:4], raw[4:6], raw[6:8], raw[8:10], raw[10:]), nil
}

func (s *Store) stage(data []byte) (string, error) {
	if len(data) > maxRecordBytes {
		return "", errors.New("state record exceeds write budget")
	}
	id, err := randomID()
	if err != nil {
		return "", err
	}
	name := ".pending-" + id
	f, err := s.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	_, writeErr := f.Write(append(data, '\n'))
	if writeErr == nil {
		writeErr = f.Sync()
	}
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		s.root.Remove(name)
		return "", errors.Join(writeErr, closeErr)
	}
	return name, nil
}

func (s *Store) sync() error {
	f, err := s.root.Open(".")
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

func (s *Store) WriteHealth(health any) error {
	data, err := json.Marshal(health)
	if err != nil {
		return err
	}
	name, err := s.stage(data)
	if err != nil {
		return err
	}
	defer s.root.Remove(name)
	if err = s.root.Rename(name, "health.json"); err != nil {
		return err
	}
	return s.sync()
}

func (s *Store) ReadHealth(out any) error { return s.read("health.json", out) }

// LeaseHeld observes an existing kernel lease without creating state files.
func (s *Store) LeaseHeld() (bool, error) {
	lease, err := s.acquire(false)
	if errors.Is(err, ErrInUse) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return false, lease.Close()
}

func safeFile(info os.FileInfo) bool {
	return info.Mode().IsRegular() && info.Mode().Perm() == 0600 && owned(info)
}
