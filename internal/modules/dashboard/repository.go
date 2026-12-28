package dashboard

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"time"

	"mk_parkir_v2/internal/modules/access"
)

type Day struct {
	Label, Date string
	Amount      int64
	Count       int
	Height      int
}
type Transaction struct {
	Receipt, Vehicle, Cashier, Time string
	Amount                          int64
}
type RateSummary struct {
	Name    string
	Count   int
	Amount  int64
	Percent int
}
type Summary struct {
	Revenue                        int64
	Transactions, Cashiers, Stores int
	Days                           []Day
	Recent                         []Transaction
	Rates                          []RateSummary
	WeekRevenue                    int64
	TodayLabel, StoreLabel, Scope  string
	HasStore, HasData              bool
}
type Repository struct{ DB *sql.DB }

func (r *Repository) Summary(ctx context.Context, identity *access.Identity) (Summary, error) {
	result := Summary{Stores: len(identity.Stores), StoreLabel: "Belum ada store", Scope: "Transaksi Anda"}
	loc, _ := time.LoadLocation("Asia/Jakarta")
	if loc == nil {
		loc = time.UTC
	}
	if identity.Store != nil {
		if location, err := time.LoadLocation(identity.Store.Timezone); err == nil {
			loc = location
		}
		result.HasStore = true
		result.StoreLabel = identity.Store.Code + " · " + identity.Store.Name
	}
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	weekdays := []string{"Min", "Sen", "Sel", "Rab", "Kam", "Jum", "Sab"}
	for n := 6; n >= 0; n-- {
		date := today.AddDate(0, 0, -n)
		result.Days = append(result.Days, Day{Label: weekdays[date.Weekday()], Date: date.Format("02 Jan"), Height: 3})
	}
	if !result.HasStore {
		return result, nil
	}
	if identity.Can("reports.view") {
		result.Scope = "Seluruh transaksi store"
	}
	if !identity.Can("parking.view") && !identity.Can("reports.view") {
		result.Scope = "Akses ringkasan transaksi belum diberikan"
		return result, nil
	}
	where := `store_id=? AND status='paid'`
	args := []any{identity.Store.ID}
	if !identity.Can("reports.view") {
		where += ` AND cashier_id=?`
		args = append(args, identity.User.ID)
	}
	start, end := today.UTC(), today.AddDate(0, 0, 1).UTC()
	todayArgs := append(append([]any{}, args...), start, end)
	if err := r.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount_rupiah),0),COUNT(*) FROM parking_transactions WHERE `+where+` AND paid_at>=? AND paid_at<?`, todayArgs...).Scan(&result.Revenue, &result.Transactions); err != nil {
		return result, err
	}
	if err := r.DB.QueryRowContext(ctx, `SELECT COUNT(DISTINCT su.id) FROM store_users su JOIN users u ON u.id=su.user_id JOIN store_user_roles ur ON ur.store_user_id=su.id JOIN roles r ON r.id=ur.role_id WHERE su.store_id=? AND su.is_active=1 AND u.is_active=1 AND r.name='kasir'`, identity.Store.ID).Scan(&result.Cashiers); err != nil {
		return result, err
	}
	// Offset numerik tidak membutuhkan tabel zona waktu MariaDB.
	_, offset := today.Zone()
	sign := "+"
	if offset < 0 {
		sign = "-"
		offset = -offset
	}
	zone := fmt.Sprintf("%s%02d:%02d", sign, offset/3600, offset%3600/60)
	weekArgs := append([]any{zone}, args...)
	weekArgs = append(weekArgs, today.AddDate(0, 0, -6).UTC(), end)
	rows, err := r.DB.QueryContext(ctx, `SELECT DATE(CONVERT_TZ(paid_at,'+00:00',?)),COALESCE(SUM(amount_rupiah),0),COUNT(*) FROM parking_transactions WHERE `+where+` AND paid_at>=? AND paid_at<? GROUP BY 1 ORDER BY 1`, weekArgs...)
	if err != nil {
		return result, err
	}
	max := int64(0)
	for rows.Next() {
		var date time.Time
		var amount int64
		var count int
		if err := rows.Scan(&date, &amount, &count); err != nil {
			rows.Close()
			return result, err
		}
		for n := range result.Days {
			if result.Days[n].Date == date.Format("02 Jan") {
				result.Days[n].Amount = amount
				result.Days[n].Count = count
			}
		}
		result.WeekRevenue += amount
		if amount > max {
			max = amount
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return result, err
	}
	for n := range result.Days {
		if max > 0 {
			result.Days[n].Height = int(math.Max(3, float64(result.Days[n].Amount)/float64(max)*100))
		}
	}
	result.HasData = result.WeekRevenue > 0 || result.Transactions > 0
	rows, err = r.DB.QueryContext(ctx, `SELECT receipt_number,parking_rate_name_snapshot,cashier_name_snapshot,paid_at,amount_rupiah FROM parking_transactions WHERE `+where+` ORDER BY paid_at DESC,id DESC LIMIT 5`, args...)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var item Transaction
		var at time.Time
		if err := rows.Scan(&item.Receipt, &item.Vehicle, &item.Cashier, &at, &item.Amount); err != nil {
			rows.Close()
			return result, err
		}
		item.Time = at.In(loc).Format("02 Jan · 15:04")
		result.Recent = append(result.Recent, item)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return result, err
	}
	rows, err = r.DB.QueryContext(ctx, `SELECT parking_rate_name_snapshot,COUNT(*),COALESCE(SUM(amount_rupiah),0) FROM parking_transactions WHERE `+where+` AND paid_at>=? AND paid_at<? GROUP BY parking_rate_name_snapshot ORDER BY COUNT(*) DESC,parking_rate_name_snapshot LIMIT 4`, todayArgs...)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var item RateSummary
		if err := rows.Scan(&item.Name, &item.Count, &item.Amount); err != nil {
			rows.Close()
			return result, err
		}
		if result.Transactions > 0 {
			item.Percent = int(float64(item.Count) / float64(result.Transactions) * 100)
		}
		result.Rates = append(result.Rates, item)
	}
	err = rows.Err()
	rows.Close()
	return result, err
}
