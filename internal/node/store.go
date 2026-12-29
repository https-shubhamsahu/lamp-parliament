package node

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/https-shubhamsahu/lamp-parliament/internal/raft"
)

// store keeps a member's papers: who it is, who sits in the House, its last
// vote for Speaker, and the minutes, one JSON line per entry.
type store struct {
	dir  string
	file *os.File
	ends []int64 // file offset after each entry
}

type ballot struct {
	Term uint64 `json:"term"`
	For  int    `json:"for"`
}

func openStore(dir string) (*store, ballot, []raft.Entry, error) {
	var b ballot
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, b, nil, err
	}
	if err := readJSON(filepath.Join(dir, "vote.json"), &b); err != nil {
		return nil, b, nil, err
	}
	path := filepath.Join(dir, "minutes.jsonl")
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, b, nil, err
	}
	s := &store{dir: dir}
	var log []raft.Entry
	var at int64
	for len(raw) > 0 {
		line, rest, whole := bytes.Cut(raw, []byte("\n"))
		if !whole {
			break // power went out in the middle of a line, before anybody was told about it
		}
		var e raft.Entry
		if err := json.Unmarshal(line, &e); err != nil {
			return nil, b, nil, fmt.Errorf("%s: entry %d is damaged: %w", path, len(log)+1, err)
		}
		at += int64(len(line)) + 1
		log, s.ends, raw = append(log, e), append(s.ends, at), rest
	}
	if s.file, err = os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644); err != nil {
		return nil, b, nil, err
	}
	if err := s.file.Truncate(at); err != nil {
		return nil, b, nil, err
	}
	return s, b, log, nil
}

func (s *store) SaveVote(term uint64, votedFor int) error {
	return writeJSON(filepath.Join(s.dir, "vote.json"), ballot{term, votedFor})
}

func (s *store) Append(after uint64, entries []raft.Entry) error {
	if after > uint64(len(s.ends)) {
		return fmt.Errorf("the minutes end at %d, cannot write after %d", len(s.ends), after)
	}
	var at int64
	if after > 0 {
		at = s.ends[after-1]
	}
	if after < uint64(len(s.ends)) {
		if err := s.file.Truncate(at); err != nil {
			return err
		}
		s.ends = s.ends[:after]
	}
	var buf bytes.Buffer
	for _, e := range entries {
		b, err := json.Marshal(e)
		if err != nil {
			return err
		}
		buf.Write(append(b, '\n'))
		s.ends = append(s.ends, at+int64(buf.Len()))
	}
	if _, err := s.file.WriteAt(buf.Bytes(), at); err != nil {
		return err
	}
	return s.file.Sync()
}

func (s *store) Close() error { return s.file.Close() }

// identity returns this device's name, made up once and kept on its disk.
func identity(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "id.json")
	var id string
	if err := readJSON(path, &id); err != nil || id != "" {
		return id, err
	}
	var b [4]byte
	rand.Read(b[:])
	id = hex.EncodeToString(b[:])
	return id, writeJSON(path, id)
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// writeJSON replaces a file in one step, so a power cut leaves the old or the new one.
func writeJSON(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp := path + ".new"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	d, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}
