package history

import (
	"path/filepath"
	"testing"
	"time"
)

func TestStoreAppendAndLast(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)

	entry := Entry{
		ID:        "run-123",
		CreatedAt: now,
		Repositories: []Repository{
			{
				FullName: "owner/mock-project",
				Reasons:  []string{"stale"},
			},
		},
	}
	if err := store.Append(entry); err != nil {
		t.Fatalf("Append returned error: %v", err)
	}

	last, err := store.Last()
	if err != nil {
		t.Fatalf("Last returned error: %v", err)
	}
	if last.ID != "run-123" {
		t.Fatalf("expected run-123, got %q", last.ID)
	}
	if len(last.Repositories) != 1 || last.Repositories[0].FullName != "owner/mock-project" {
		t.Fatalf("unexpected repositories: %+v", last.Repositories)
	}
	if store.Path() != filepath.Join(dir, "clean-history.jsonl") {
		t.Fatalf("unexpected path: %s", store.Path())
	}
}

func TestStoreLastReturnsEmptyWhenMissing(t *testing.T) {
	_, err := NewStore(t.TempDir()).Last()
	if err == nil {
		t.Fatal("expected missing history to return an error")
	}
}

func TestStoreListReturnsNewestEntriesFirst(t *testing.T) {
	store := NewStore(t.TempDir())
	older := time.Date(2026, 5, 26, 12, 0, 0, 0, time.UTC)
	newer := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)

	if err := store.Append(Entry{
		ID:        "older",
		CreatedAt: older,
		Repositories: []Repository{
			{FullName: "owner/old"},
		},
	}); err != nil {
		t.Fatalf("Append older returned error: %v", err)
	}
	if err := store.Append(Entry{
		ID:        "newer",
		CreatedAt: newer,
		Repositories: []Repository{
			{FullName: "owner/new"},
		},
	}); err != nil {
		t.Fatalf("Append newer returned error: %v", err)
	}

	entries, err := store.List(1)
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	if len(entries) != 1 || entries[0].ID != "newer" {
		t.Fatalf("expected newest entry only, got %+v", entries)
	}
}

func TestStoreGetFindsEntryByID(t *testing.T) {
	store := NewStore(t.TempDir())
	now := time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC)

	if err := store.Append(Entry{
		ID:        "run-one",
		CreatedAt: now.Add(-time.Hour),
		Repositories: []Repository{
			{FullName: "owner/one"},
		},
	}); err != nil {
		t.Fatalf("Append run-one returned error: %v", err)
	}
	if err := store.Append(Entry{
		ID:        "run-two",
		CreatedAt: now,
		Repositories: []Repository{
			{FullName: "owner/two"},
		},
	}); err != nil {
		t.Fatalf("Append run-two returned error: %v", err)
	}

	entry, err := store.Get("run-one")
	if err != nil {
		t.Fatalf("Get returned error: %v", err)
	}
	if entry.ID != "run-one" || entry.Repositories[0].FullName != "owner/one" {
		t.Fatalf("unexpected entry: %+v", entry)
	}
}

func TestStoreGetMissingIDReturnsError(t *testing.T) {
	store := NewStore(t.TempDir())
	err := store.Append(Entry{
		ID:        "run-one",
		CreatedAt: time.Date(2026, 5, 27, 12, 0, 0, 0, time.UTC),
		Repositories: []Repository{
			{FullName: "owner/one"},
		},
	})
	if err != nil {
		t.Fatalf("Append returned error: %v", err)
	}

	_, err = store.Get("missing")
	if err == nil {
		t.Fatal("expected missing id to return an error")
	}
}
