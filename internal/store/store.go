package store

import (
	"errors"
	"time"
)

var ErrNotFound = errors.New("nie znaleziono")
var ErrNameTaken = errors.New("nazwa zajęta")

type List struct {
	ID        int64
	Name      string
	PinHash   string
	CreatedAt time.Time
}

type Item struct {
	ID            int64
	ListID        int64
	URL           string
	Title         string
	PriceAmount   string
	PriceCurrency string
	ImageURL      string
	ImageLocal    string
	Source        string
	CreatedAt     time.Time
}

type Store interface {
	CreateList(name, pinHash string) (*List, error)
	Lists() ([]List, error)
	List(id int64) (*List, error)
	Items(listID int64) ([]Item, error)
	AddItem(it *Item) error
	DeleteItem(listID, itemID int64) error
	Item(id int64) (*Item, error)
	AllItems() ([]Item, error)
	UpdateItemData(it *Item) error
	SetImageLocal(itemID int64, name string) error
	ItemsMissingLocalImage() ([]Item, error)
	Close() error
}
