package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/sreenivas-sadhu-prabhakara/bio-medical-waste-manifest-tracker/internal/bmw"
)

// Store keeps the register in memory and on disk in one plain JSON file.
//
// There is no database and no server. The file sits wherever the clinic points
// -data at, so it can live in a folder that is already being backed up. Writes
// go to a temporary file in the same directory and are then renamed over the
// old one, so a crash, a full disk or a closed laptop leaves the previous good
// file intact rather than half of a new one. A statutory register that can be
// half-written by a power cut is not a register.
type Store struct {
	mu       sync.RWMutex
	path     string
	register *bmw.Register
}

// OpenStore loads the data file, or starts an empty register if there is not
// one yet. It does not create the file until something is saved, so running the
// tool to look at it leaves nothing behind.
func OpenStore(path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", path, err)
	}
	s := &Store{path: absolute, register: bmw.New()}

	raw, err := os.ReadFile(absolute)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the data file %s: %w", absolute, err)
	}
	if len(raw) == 0 {
		return s, nil
	}
	loaded := bmw.New()
	if err := json.Unmarshal(raw, loaded); err != nil {
		// Refusing to start is the right answer here. A register the tool
		// cannot read in full is not one it should start appending to: the next
		// save would write back whatever it managed to parse and silently drop
		// the rest, which is the one thing an append-only record must never do.
		return nil, fmt.Errorf("the data file %s is not valid JSON and has not been touched: %w", absolute, err)
	}
	loaded.Normalise()
	s.register = loaded
	return s, nil
}

// Path is where the data file lives, printed at startup and shown in the
// interface so the clinic always knows which file it is writing to.
func (s *Store) Path() string { return s.path }

// Read runs fn against the register under a read lock. fn must not keep the
// pointer or change anything behind it.
func (s *Store) Read(fn func(r *bmw.Register)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.register)
}

// Write runs fn against the register under a write lock and saves the file if
// fn succeeds. Nothing is saved if fn fails, and the domain validates every
// append before it touches the ledger, so a rejected entry leaves memory
// untouched too.
//
// If the save itself fails the in-memory register is rolled back to what was on
// disk, because an entry that is in memory and not in the file is an entry the
// clinic will believe it recorded.
func (s *Store) Write(fn func(r *bmw.Register) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	before := s.snapshot()
	if err := fn(s.register); err != nil {
		return err
	}
	if err := s.save(); err != nil {
		s.register = before
		return err
	}
	return nil
}

// snapshot is a deep enough copy to roll back to: the entries are a slice of
// values with no pointers in them, so copying the slice copies the register.
func (s *Store) snapshot() *bmw.Register {
	clone := *s.register
	clone.Ledger.Entries = append([]bmw.Entry(nil), s.register.Ledger.Entries...)
	return &clone
}

// save writes the data file atomically: a temporary file in the same directory,
// flushed to disk, then renamed over the target.
func (s *Store) save() error {
	raw, err := json.MarshalIndent(s.register, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode the register: %w", err)
	}
	raw = append(raw, '\n')

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("could not create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(s.path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("could not write beside %s: %w", s.path, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // harmless once the rename has happened

	// The register is a clinic's own statutory record. It is readable by its
	// owner and nobody else.
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("could not set permissions on %s: %w", tmpName, err)
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("could not write %s: %w", tmpName, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("could not flush %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("could not close %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("could not replace %s: %w", s.path, err)
	}
	return nil
}
