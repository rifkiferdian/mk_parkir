package parking

import (
	"database/sql"
	"github.com/gin-gonic/gin"
	"mk_parkir_v2/internal/http/response"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type History struct {
	RateID                       uint64
	Rates                        []Rate
	Items                        []Receipt
	Query, Start, End, Method    string
	Total, Page, Pages, From, To int
	Revenue, Cash, Noncash       int64
	Previous, Next               string
	ExportURL                    string
	PageLinks                    []HistoryPage
}

type HistoryPage struct {
	Number  int
	URL     string
	Current bool
}

func (h *Handler) History(c *gin.Context)       { h.history(c, false) }
func (h *Handler) ExportHistory(c *gin.Context) { h.history(c, true) }
func (h *Handler) history(c *gin.Context, export bool) {
	actor := response.Identity(c)
	if actor.Store == nil {
		h.Render.Error(c, 400, "Pilih store terlebih dahulu.")
		return
	}
	loc, err := time.LoadLocation(actor.Store.Timezone)
	if err != nil {
		loc = time.UTC
	}
	list := History{Query: strings.TrimSpace(c.Query("q")), Start: c.Query("start"), End: c.Query("end"), Method: c.Query("method")}
	if len([]rune(list.Query)) > 100 {
		list.Query = string([]rune(list.Query)[:100])
	}
	if list.Method != "cash" && list.Method != "noncash" {
		list.Method = ""
	}
	if value := c.Query("rate_id"); value != "" {
		list.RateID, err = strconv.ParseUint(value, 10, 64)
		if err != nil {
			h.Render.Error(c, 400, "Jenis tarif tidak valid.")
			return
		}
	}
	rateRows, err := h.DB.QueryContext(c.Request.Context(), "SELECT id,name FROM parking_rates WHERE store_id=? ORDER BY name,id", actor.Store.ID)
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	for rateRows.Next() {
		var rate Rate
		if err = rateRows.Scan(&rate.ID, &rate.Name); err != nil {
			rateRows.Close()
			h.Render.ServerError(c, err)
			return
		}
		list.Rates = append(list.Rates, rate)
	}
	err = rateRows.Err()
	rateRows.Close()
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	where := "store_id=?"
	args := []any{actor.Store.ID}
	if actor.CashierMode() {
		where += " AND cashier_id=?"
		args = append(args, actor.User.ID)
	}
	if list.RateID > 0 {
		where += " AND parking_rate_id=?"
		args = append(args, list.RateID)
	}
	if list.Query != "" {
		where += " AND (receipt_number LIKE ? OR cashier_name_snapshot LIKE ? OR parking_rate_name_snapshot LIKE ? OR payment_reference LIKE ? OR CONCAT(store_code_snapshot,'-',DATE_FORMAT(paid_at,'%y%m%d'),'-',LPAD(id,GREATEST(6,CHAR_LENGTH(id)),'0')) LIKE ?)"
		q := "%" + list.Query + "%"
		args = append(args, q, q, q, q, q)
	}
	var start, end time.Time
	if list.Start != "" {
		start, err = time.ParseInLocation("2006-01-02", list.Start, loc)
		if err != nil {
			h.Render.Error(c, 400, "Tanggal awal tidak valid.")
			return
		}
		where += " AND paid_at>=?"
		args = append(args, start.UTC())
	}
	if list.End != "" {
		end, err = time.ParseInLocation("2006-01-02", list.End, loc)
		if err != nil {
			h.Render.Error(c, 400, "Tanggal akhir tidak valid.")
			return
		}
		where += " AND paid_at<?"
		args = append(args, end.AddDate(0, 0, 1).UTC())
	}
	if !start.IsZero() && !end.IsZero() && end.Before(start) {
		h.Render.Error(c, 400, "Tanggal akhir harus sama atau setelah tanggal awal.")
		return
	}
	if list.Method != "" {
		where += " AND payment_method=?"
		args = append(args, list.Method)
	}
	if export {
		h.exportHistory(c, where, args, loc)
		return
	}
	err = h.DB.QueryRowContext(c.Request.Context(), "SELECT COUNT(*),COALESCE(SUM(CASE WHEN status='paid' THEN amount_rupiah ELSE 0 END),0),COALESCE(SUM(CASE WHEN status='paid' AND payment_method='cash' THEN amount_rupiah ELSE 0 END),0),COALESCE(SUM(CASE WHEN status='paid' AND payment_method='noncash' THEN amount_rupiah ELSE 0 END),0) FROM parking_transactions WHERE "+where, args...).Scan(&list.Total, &list.Revenue, &list.Cash, &list.Noncash)
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	list.Pages = (list.Total + 19) / 20
	if list.Pages < 1 {
		list.Pages = 1
	}
	list.Page, _ = strconv.Atoi(c.Query("page"))
	if list.Page < 1 {
		list.Page = 1
	}
	if list.Page > list.Pages {
		list.Page = list.Pages
	}
	offset := (list.Page - 1) * 20
	queryArgs := append(append([]any{}, args...), offset)
	rows, err := h.DB.QueryContext(c.Request.Context(), "SELECT t.id,t.receipt_number,t.parking_rate_name_snapshot,t.cashier_name_snapshot,t.paid_at,t.amount_rupiah,t.cash_received,t.payment_method,t.payment_reference,t.store_code_snapshot,t.status,t.cancellation_reason,COALESCE(f.id,0) FROM (SELECT * FROM parking_transactions WHERE "+where+") t LEFT JOIN parking_refunds f ON f.transaction_id=t.id ORDER BY t.paid_at DESC,t.id DESC LIMIT 20 OFFSET ?", queryArgs...)
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var r Receipt
		var paid time.Time
		var cash sql.NullInt64
		if err = rows.Scan(&r.ID, &r.Number, &r.Rate, &r.Cashier, &paid, &r.Amount, &cash, &r.Method, &r.Reference, &r.StoreCode, &r.Status, &r.Reason, &r.Refund.ID); err != nil {
			h.Render.ServerError(c, err)
			return
		}
		r.CashRecorded = r.Method == "cash" && cash.Valid
		if r.CashRecorded {
			r.Cash = cash.Int64
			r.Change = r.Cash - r.Amount
		}
		r.Time = paid.In(loc).Format("02/01/2006 15:04:05")
		r.Number = displayNumber(r.Number, r.StoreCode, r.ID, paid)
		list.Items = append(list.Items, r)
	}
	if err = rows.Err(); err != nil {
		h.Render.ServerError(c, err)
		return
	}
	if list.Total > 0 {
		list.From = offset + 1
		list.To = offset + len(list.Items)
	}
	link := func(page int) string {
		v := url.Values{"q": {list.Query}, "start": {list.Start}, "end": {list.End}, "method": {list.Method}, "page": {strconv.Itoa(page)}, "rate_id": {strconv.FormatUint(list.RateID, 10)}}
		return "/parking?" + v.Encode()
	}
	exportQuery := url.Values{"q": {list.Query}, "start": {list.Start}, "end": {list.End}, "method": {list.Method}, "rate_id": {strconv.FormatUint(list.RateID, 10)}}
	list.ExportURL = "/parking/export.xlsx?" + exportQuery.Encode()
	first, last := list.Page-2, list.Page+2
	if first < 1 {
		first = 1
	}
	if last > list.Pages {
		last = list.Pages
	}
	for page := first; page <= last; page++ {
		list.PageLinks = append(list.PageLinks, HistoryPage{Number: page, URL: link(page), Current: page == list.Page})
	}
	if list.Page > 1 {
		list.Previous = link(list.Page - 1)
	}
	if list.Page < list.Pages {
		list.Next = link(list.Page + 1)
	}
	h.Render.HTML(c, 200, "parking-history", gin.H{"Title": "Riwayat Transaksi", "List": list, "Cancelled": c.Query("cancelled") == "1", "RefundSaved": c.Query("refunded") == "1"})
}
