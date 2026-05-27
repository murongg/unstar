package auth

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type Store struct {
	dir string
}

type Status struct {
	Configured  bool
	MaskedToken string
	Path        string
}

func NewStore(dir string) *Store {
	return &Store{dir: dir}
}

func (s *Store) Save(token string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return errors.New("token cannot be empty")
	}

	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}

	return os.WriteFile(s.TokenPath(), []byte(token+"\n"), 0o600)
}

func (s *Store) Load() (string, error) {
	contents, err := os.ReadFile(s.TokenPath())
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(contents)), nil
}

func (s *Store) Delete() error {
	err := os.Remove(s.TokenPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (s *Store) Status() (Status, error) {
	token, err := s.Load()
	if err != nil {
		return Status{}, err
	}

	return Status{
		Configured:  token != "",
		MaskedToken: Mask(token),
		Path:        s.TokenPath(),
	}, nil
}

func (s *Store) TokenPath() string {
	return filepath.Join(s.dir, "token")
}

func Mask(token string) string {
	token = strings.TrimSpace(token)
	if token == "" {
		return ""
	}
	if len(token) <= 8 {
		return "****"
	}
	return token[:4] + "..." + token[len(token)-4:]
}
