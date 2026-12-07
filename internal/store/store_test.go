package store

import (
	"path/filepath"
	"testing"
)

func TestBackup(t *testing.T) {
	d := t.TempDir()
	s, err := OpenSQLite(filepath.Join(d, "p.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	l, _ := s.CreateList("Ala", "x")
	s.AddItem(&Item{ListID: l.ID, URL: "https://a", Title: "T"})
	f, err := s.Backup(filepath.Join(d, "b"), 14)
	if err != nil {
		t.Fatal(err)
	}
	b, err := OpenSQLite(f)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if it, _ := b.Items(l.ID); len(it) != 1 {
		t.Fatalf("kopia nie zawiera danych: %v", it)
	}
}
