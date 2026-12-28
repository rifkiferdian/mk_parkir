package user

import (
	"mk_parkir_v2/internal/modules/access"
	"time"
)

type User struct {
	ID                           uint64
	Name, Username               string
	Active, Superadmin, Editable bool
	UpdatedAt                    time.Time
	StoreCodes, RoleNames        string
	Memberships                  int
}

func (u User) Version() int64 { return u.UpdatedAt.UnixMicro() }

type Input struct {
	Name, Username, Password, Confirmation, Status string
	Superadmin                                     bool
	StoreID, RoleID                                uint64
	Version                                        int64
}
type Filter struct {
	Query, Status string
	Page          int
	StoreID       uint64
}
type List struct {
	Items                                                             []User
	Filter                                                            Filter
	Total, Active, Inactive, Matched, Pages, From, To, Previous, Next int
	HasPrevious, HasNext                                              bool
	PageLinks                                                         []PageLink
}
type PageLink struct {
	Number  int
	URL     string
	Current bool
}
type StoreChoice struct {
	ID         uint64
	Code, Name string
	Active     bool
}
type Membership struct {
	ID, StoreID          uint64
	StoreCode, StoreName string
	Active, StoreActive  bool
	Roles, Direct        []string
}
type Assignment struct {
	StoreID                uint64
	Status                 string
	RoleIDs, PermissionIDs []uint64
	Version                int64
}
type AssignmentOptions struct {
	User        User
	Assignments []Membership
	Stores      []StoreChoice
	Roles       []access.Role
	Groups      []access.PermissionGroup
}
