package history

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var ErrNoHistory = errors.New("no cleanup history found")
var ErrEntryNotFound = errors.New("cleanup history entry not found")

type Store struct {
	dir string
}

type Entry struct {
	ID           string       `json:"id"`
	CreatedAt    time.Time    `json:"created_at"`
	Repositories []Repository `json:"repositories"`
}

type Repository struct {
	FullName string   `json:"full_name"`
	Reasons  []string `json:"reasons,omitempty"`
}

func NewStore(dir string) *Store {
	return &Store{dir: dir}
}

func (s *Store) Append(entry Entry) error {
	if s == nil {
		return errors.New("history store is not configured")
	}
	if strings.TrimSpace(entry.ID) == "" {
		return errors.New("history entry id is required")
	}
	if entry.CreatedAt.IsZero() {
		return errors.New("history entry creation time is required")
	}
	if len(entry.Repositories) == 0 {
		return errors.New("history entry repositories are required")
	}

	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}

	file, err := os.OpenFile(s.Path(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()

	encoded, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	if _, err := file.Write(append(encoded, '\n')); err != nil {
		return err
	}
	return nil
}

func (s *Store) Last() (Entry, error) {
	entries, err := s.readAll()
	if err != nil {
		return Entry{}, err
	}
	if len(entries) == 0 {
		return Entry{}, ErrNoHistory
	}
	return entries[len(entries)-1], nil
}

func (s *Store) List(limit int) ([]Entry, error) {
	entries, err := s.readAll()
	if err != nil {
		return nil, err
	}
	for left, right := 0, len(entries)-1; left < right; left, right = left+1, right-1 {
		entries[left], entries[right] = entries[right], entries[left]
	}
	if limit > 0 && limit < len(entries) {
		entries = entries[:limit]
	}
	return entries, nil
}

func (s *Store) Get(id string) (Entry, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Entry{}, ErrEntryNotFound
	}

	entries, err := s.readAll()
	if err != nil {
		return Entry{}, err
	}
	for _, entry := range entries {
		if entry.ID == id {
			return entry, nil
		}
	}
	return Entry{}, fmt.Errorf("%w: %s", ErrEntryNotFound, id)
}

func (s *Store) readAll() ([]Entry, error) {
	if s == nil {
		return nil, errors.New("history store is not configured")
	}

	file, err := os.Open(s.Path())
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNoHistory
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()

	entries := make([]Entry, 0)
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var entry Entry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			return nil, fmt.Errorf("decode cleanup history: %w", err)
		}
		entries = append(entries, entry)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, ErrNoHistory
	}
	return entries, nil
}

func (s *Store) Path() string {
	return filepath.Join(s.dir, "clean-history.jsonl")
}
