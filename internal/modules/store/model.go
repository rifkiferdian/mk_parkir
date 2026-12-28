package store

import "time"

type Store struct {
	ID                                           uint64
	Code, Name, Address, Timezone, ReceiptFooter string
	Active                                       bool
	CreatedAt, UpdatedAt                         time.Time
	Users, Rates                                 int
}

func (s Store) Version() int64 { return s.UpdatedAt.UnixMicro() }

type Input struct {
	Code, Name, Address, Timezone, ReceiptFooter, Status string
	Version                                              int64
}

type FieldErrors map[string]string

func (e FieldErrors) Error() string { return "Data store belum valid." }

type Filter struct {
	Query, Status string
	Page          int
}
type Stats struct{ Total, Active, Inactive int }
type List struct {
	Items                                  []Store
	Stats                                  Stats
	Filter                                 Filter
	Total, Pages, From, To, Previous, Next int
	HasPrevious, HasNext                   bool
	PageLinks                              []PageLink
}
type PageLink struct {
	Number  int
	URL     string
	Current bool
}

type Zone struct{ Value, Label string }

var Zones = []Zone{
	{"Asia/Jakarta", "WIB · Jakarta (UTC+7)"},
	{"Asia/Makassar", "WITA · Makassar (UTC+8)"},
	{"Asia/Jayapura", "WIT · Jayapura (UTC+9)"},
}
