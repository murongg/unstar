package auth

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoreSavesLoadsAndMasksToken(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "config"))

	if err := store.Save("ghp_1234567890abcdef"); err != nil {
		t.Fatalf("Save returned error: %v", err)
	}

	token, err := store.Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if token != "ghp_1234567890abcdef" {
		t.Fatalf("expected saved token, got %q", token)
	}

	status, err := store.Status()
	if err != nil {
		t.Fatalf("Status returned error: %v", err)
	}
	if !status.Configured {
		t.Fatal("expected token to be configured")
	}
	if status.MaskedToken != "ghp_...cdef" {
		t.Fatalf("unexpected masked token: %q", status.MaskedToken)
	}
}

func TestStoreWritesTokenFileWithPrivatePermissions(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "config"))

	if err := store.Save("ghp_private_token"); err != nil {
		t.Fatalf("Save returned error: %v", err)
	}

	info, err := os.Stat(store.TokenPath())
	if err != nil {
		t.Fatalf("Stat returned error: %v", err)
	}

	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("expected token file mode 0600, got %o", got)
	}
}

func TestStoreDeleteRemovesToken(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "config"))

	if err := store.Save("ghp_private_token"); err != nil {
		t.Fatalf("Save returned error: %v", err)
	}
	if err := store.Delete(); err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}

	status, err := store.Status()
	if err != nil {
		t.Fatalf("Status returned error: %v", err)
	}
	if status.Configured {
		t.Fatal("expected token to be removed")
	}
}

func TestLoadMissingTokenReturnsEmptyString(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "config"))

	token, err := store.Load()
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if token != "" {
		t.Fatalf("expected empty token, got %q", token)
	}
}
