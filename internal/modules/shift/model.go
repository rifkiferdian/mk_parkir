package shift

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

var ErrInput = errors.New("Data shift belum valid")
var ErrConflict = errors.New("Shift sudah berubah. Muat ulang halaman dan periksa kembali.")
var ErrForbidden = errors.New("Anda tidak memiliki izin untuk tindakan shift ini.")
var ErrNotFound = errors.New("Shift tidak ditemukan pada store ini.")

type Shift struct {
	PendingRefunds                                       int
	PendingCash, PendingNoncash                          int64
	ID, StoreID, CashierID                               uint64
	Cashier, Status, ClosingNote, ApprovalNote, Approver string
	Period, PeriodLabel                                  string
	Opening, Cash, Noncash, Expected, Difference         int64
	Counted                                              *int64
	Paid, Cancelled                                      int
	OpenedAt                                             time.Time
	ClosedAt, ApprovedAt                                 *time.Time
	Opened, Closed, Approved                             string
	CanClose, CanApprove                                 bool
}
type Totals struct {
	Cash, Noncash   int64
	Paid, Cancelled int
}

func ParseMoney(value string) (int64, error) {
	value = strings.ReplaceAll(strings.TrimSpace(value), ".", "")
	if value == "" {
		return 0, errors.New("Nominal wajib diisi.")
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return 0, errors.New("Nominal harus berupa rupiah bulat minimal 0.")
		}
	}
	amount, err := strconv.ParseInt(value, 10, 64)
	if err != nil || amount > 9007199254740991 {
		return 0, errors.New("Nominal terlalu besar.")
	}
	return amount, nil
}
