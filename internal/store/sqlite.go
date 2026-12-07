package store

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type SQLite struct{ db *sql.DB }

const schema = `
CREATE TABLE IF NOT EXISTS lists(
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL UNIQUE COLLATE NOCASE,
  pin_hash TEXT NOT NULL,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS items(
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  list_id INTEGER NOT NULL REFERENCES lists(id) ON DELETE CASCADE,
  url TEXT NOT NULL,
  title TEXT NOT NULL,
  price_amount TEXT NOT NULL DEFAULT '',
  price_currency TEXT NOT NULL DEFAULT '',
  image_url TEXT NOT NULL DEFAULT '',
  source TEXT NOT NULL DEFAULT '',
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS items_list ON items(list_id);
`

func OpenSQLite(path string) (*SQLite, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		return nil, err
	}
	// migracja: lokalna kopia zdjęcia
	if _, err := db.Exec(`ALTER TABLE items ADD COLUMN image_local TEXT NOT NULL DEFAULT ''`); err != nil && !strings.Contains(err.Error(), "duplicate column") {
		return nil, err
	}
	return &SQLite{db}, nil
}

func (s *SQLite) Close() error { return s.db.Close() }

func (s *SQLite) CreateList(name, pinHash string) (*List, error) {
	res, err := s.db.Exec(`INSERT INTO lists(name,pin_hash) VALUES(?,?)`, name, pinHash)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return nil, ErrNameTaken
		}
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.List(id)
}

func (s *SQLite) Lists() ([]List, error) {
	rows, err := s.db.Query(`SELECT id,name,pin_hash,created_at FROM lists ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []List
	for rows.Next() {
		var l List
		if err := rows.Scan(&l.ID, &l.Name, &l.PinHash, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *SQLite) List(id int64) (*List, error) {
	var l List
	err := s.db.QueryRow(`SELECT id,name,pin_hash,created_at FROM lists WHERE id=?`, id).
		Scan(&l.ID, &l.Name, &l.PinHash, &l.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &l, err
}

func (s *SQLite) Items(listID int64) ([]Item, error) {
	rows, err := s.db.Query(`SELECT id,list_id,url,title,price_amount,price_currency,image_url,image_local,source,created_at
		FROM items WHERE list_id=? ORDER BY id DESC`, listID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Item
	for rows.Next() {
		var i Item
		if err := rows.Scan(&i.ID, &i.ListID, &i.URL, &i.Title, &i.PriceAmount, &i.PriceCurrency, &i.ImageURL, &i.ImageLocal, &i.Source, &i.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

func (s *SQLite) AddItem(it *Item) error {
	res, err := s.db.Exec(`INSERT INTO items(list_id,url,title,price_amount,price_currency,image_url,image_local,source,created_at)
		VALUES(?,?,?,?,?,?,?,?,?)`, it.ListID, it.URL, it.Title, it.PriceAmount, it.PriceCurrency, it.ImageURL, it.ImageLocal, it.Source, time.Now())
	if err != nil {
		return err
	}
	it.ID, _ = res.LastInsertId()
	return nil
}

func (s *SQLite) DeleteItem(listID, itemID int64) error {
	_, err := s.db.Exec(`DELETE FROM items WHERE id=? AND list_id=?`, itemID, listID)
	return err
}

// Backup zapisuje spójną kopię bazy (VACUUM INTO) do dir/prezenty-RRRRMMDD-GGMMSS.db
// i zostawia tylko `keep` najnowszych kopii.
func (s *SQLite) Backup(dir string, keep int) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	dst := filepath.Join(dir, "prezenty-"+time.Now().Format("20060102-150405")+".db")
	if _, err := s.db.Exec(`VACUUM INTO ?`, dst); err != nil {
		return "", err
	}
	files, _ := filepath.Glob(filepath.Join(dir, "prezenty-*.db"))
	sort.Strings(files)
	for len(files) > keep {
		os.Remove(files[0])
		files = files[1:]
	}
	return dst, nil
}

func (s *SQLite) SetImageLocal(itemID int64, name string) error {
	_, err := s.db.Exec(`UPDATE items SET image_local=? WHERE id=?`, name, itemID)
	return err
}

func (s *SQLite) ItemsMissingLocalImage() ([]Item, error) {
	rows, err := s.db.Query(`SELECT id,list_id,image_url FROM items WHERE image_url<>'' AND image_local=''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Item
	for rows.Next() {
		var i Item
		if err := rows.Scan(&i.ID, &i.ListID, &i.ImageURL); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

func (s *SQLite) Item(id int64) (*Item, error) {
	var i Item
	err := s.db.QueryRow(`SELECT id,list_id,url,title,price_amount,price_currency,image_url,image_local,source,created_at
		FROM items WHERE id=?`, id).
		Scan(&i.ID, &i.ListID, &i.URL, &i.Title, &i.PriceAmount, &i.PriceCurrency, &i.ImageURL, &i.ImageLocal, &i.Source, &i.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &i, err
}

func (s *SQLite) AllItems() ([]Item, error) {
	rows, err := s.db.Query(`SELECT id,list_id,url,title,price_amount,price_currency,image_url,image_local,source,created_at FROM items ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Item
	for rows.Next() {
		var i Item
		if err := rows.Scan(&i.ID, &i.ListID, &i.URL, &i.Title, &i.PriceAmount, &i.PriceCurrency, &i.ImageURL, &i.ImageLocal, &i.Source, &i.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

func (s *SQLite) UpdateItemData(it *Item) error {
	_, err := s.db.Exec(`UPDATE items SET title=?,price_amount=?,price_currency=?,image_url=?,image_local=?,source=? WHERE id=?`,
		it.Title, it.PriceAmount, it.PriceCurrency, it.ImageURL, it.ImageLocal, it.Source, it.ID)
	return err
}
