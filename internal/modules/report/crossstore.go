package report

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"mk_parkir_v2/internal/http/response"
	"mk_parkir_v2/internal/modules/access"
	"strings"
	"time"
)

type StoreReport struct {
	ID                                      uint64
	Code, Name, Timezone                    string
	Active                                  bool
	Paid, Cancelled                         int
	Revenue, Cash, Noncash, CancelledAmount int64
	Share                                   int
}
type CrossStoreReport struct {
	Stores                                  []StoreReport
	Revenue, Cash, Noncash, CancelledAmount int64
	Paid, Cancelled                         int
}

var errCrossStoreAccess = errors.New("Anda belum memiliki izin rekap lintas store.")

func (r *Repository) CrossStoreSummary(ctx context.Context, actor *access.Identity, startText, endText, method string) (CrossStoreReport, error) {
	var result CrossStoreReport
	tx, err := r.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	scope := ""
	args := []any{}
	if !actor.Superadmin {
		scope = ` WHERE s.is_active=1 AND EXISTS(SELECT 1 FROM store_users su WHERE su.store_id=s.id AND su.user_id=? AND su.is_active=1 AND (
 EXISTS(SELECT 1 FROM store_user_permissions up JOIN permissions p ON p.id=up.permission_id WHERE up.store_user_id=su.id AND p.name='reports.crossstore')
 OR EXISTS(SELECT 1 FROM store_user_roles ur JOIN roles role ON role.id=ur.role_id JOIN role_permissions rp ON rp.role_id=role.id JOIN permissions p ON p.id=rp.permission_id WHERE ur.store_user_id=su.id AND role.name<>'superadmin' AND p.name='reports.crossstore')
 ))`
		args = append(args, actor.User.ID)
	}
	rows, err := tx.QueryContext(ctx, "SELECT s.id,s.code,s.name,s.timezone,s.is_active FROM stores s"+scope+" ORDER BY s.code,s.id", args...)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var store StoreReport
		if err = rows.Scan(&store.ID, &store.Code, &store.Name, &store.Timezone, &store.Active); err != nil {
			rows.Close()
			return result, err
		}
		result.Stores = append(result.Stores, store)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return result, err
	}
	if len(result.Stores) == 0 && !actor.Superadmin {
		return result, errCrossStoreAccess
	}
	periods := []string{}
	params := []any{}
	for _, store := range result.Stores {
		loc, e := time.LoadLocation(store.Timezone)
		if e != nil {
			return result, e
		}
		start, e := time.ParseInLocation("2006-01-02", startText, loc)
		if e != nil {
			return result, e
		}
		end, e := time.ParseInLocation("2006-01-02", endText, loc)
		if e != nil || end.Before(start) {
			return result, errors.New("Periode tidak valid.")
		}
		periods = append(periods, "SELECT ? AS store_id,? AS start_at,? AS end_at")
		params = append(params, store.ID, start.UTC(), end.AddDate(0, 0, 1).UTC())
	}
	if len(periods) > 0 {
		methodClause := ""
		if method != "" {
			methodClause = " AND t.payment_method=?"
			params = append(params, method)
		}
		query := "SELECT period.store_id,COALESCE(SUM(CASE WHEN t.status='paid' THEN t.amount_rupiah ELSE 0 END),0),COALESCE(SUM(t.status='paid'),0),COALESCE(SUM(CASE WHEN t.status='paid' AND t.payment_method='cash' THEN t.amount_rupiah ELSE 0 END),0),COALESCE(SUM(CASE WHEN t.status='paid' AND t.payment_method='noncash' THEN t.amount_rupiah ELSE 0 END),0),COALESCE(SUM(t.status='cancelled'),0),COALESCE(SUM(CASE WHEN t.status='cancelled' THEN t.amount_rupiah ELSE 0 END),0) FROM (" + strings.Join(periods, " UNION ALL ") + ") period LEFT JOIN parking_transactions t ON t.store_id=period.store_id AND t.paid_at>=period.start_at AND t.paid_at<period.end_at" + methodClause + " GROUP BY period.store_id"
		rows, err = tx.QueryContext(ctx, query, params...)
		if err != nil {
			return result, err
		}
		positions := map[uint64]int{}
		for i, store := range result.Stores {
			positions[store.ID] = i
		}
		for rows.Next() {
			var id uint64
			var revenue, cash, noncash, cancelAmount int64
			var paid, cancelled int
			if err = rows.Scan(&id, &revenue, &paid, &cash, &noncash, &cancelled, &cancelAmount); err != nil {
				rows.Close()
				return result, err
			}
			store := &result.Stores[positions[id]]
			store.Revenue = revenue
			store.Cash = cash
			store.Noncash = noncash
			store.Paid = paid
			store.Cancelled = cancelled
			store.CancelledAmount = cancelAmount
			result.Revenue += revenue
			result.Cash += cash
			result.Noncash += noncash
			result.Paid += paid
			result.Cancelled += cancelled
			result.CancelledAmount += cancelAmount
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return result, err
		}
	}
	for i := range result.Stores {
		if result.Revenue > 0 {
			result.Stores[i].Share = int(float64(result.Stores[i].Revenue) / float64(result.Revenue) * 100)
		}
	}
	err = tx.Commit()
	return result, err
}
func (h *Handler) CrossStore(c *gin.Context) {
	actor := response.Identity(c)
	if actor == nil || !actor.Can("reports.crossstore") {
		h.Render.Error(c, 403, errCrossStoreAccess.Error())
		return
	}
	loc, _ := time.LoadLocation("Asia/Jakarta")
	now := time.Now().In(loc)
	startText, endText := c.Query("start"), c.Query("end")
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc).Format("2006-01-02")
	today := now.Format("2006-01-02")
	if startText == "" {
		startText = month
	}
	if endText == "" {
		endText = today
	}
	start, e1 := time.Parse("2006-01-02", startText)
	end, e2 := time.Parse("2006-01-02", endText)
	if e1 != nil || e2 != nil || end.Before(start) {
		h.Render.Error(c, 400, "Pilih periode tanggal yang valid.")
		return
	}
	method := c.Query("method")
	if method != "cash" && method != "noncash" {
		method = ""
	}
	result, err := h.Repository.CrossStoreSummary(c.Request.Context(), actor, startText, endText, method)
	if errors.Is(err, errCrossStoreAccess) {
		h.Render.Error(c, 403, err.Error())
		return
	}
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	preset := ""
	if startText == today && endText == today {
		preset = "today"
	} else if startText == month && endText == today {
		preset = "month"
	}
	h.Render.HTML(c, 200, "crossstore-reports", gin.H{"Title": "Rekap Lintas Store", "Report": result, "Start": startText, "End": endText, "Method": method, "TodayDate": today, "MonthStart": month, "Preset": preset, "Period": fmt.Sprintf("%s - %s", start.Format("02 Jan 2006"), end.Format("02 Jan 2006"))})
}
