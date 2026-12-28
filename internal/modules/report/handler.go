package report

import (
	"fmt"
	"github.com/gin-gonic/gin"
	"mk_parkir_v2/internal/http/response"
	"net/url"
	"strconv"
	"time"
)

type DayPage struct {
	Items                        []Group
	Total, Page, Pages, From, To int
	Previous, Next               string
	Links                        []DayPageLink
}
type DayPageLink struct {
	Number  int
	URL     string
	Current bool
}
type Handler struct {
	Repository *Repository
	Render     *response.Renderer
}

func (h *Handler) Index(c *gin.Context) {
	actor := response.Identity(c)
	if actor.Store == nil {
		h.Render.Error(c, 400, "Pilih store terlebih dahulu.")
		return
	}
	loc, err := time.LoadLocation(actor.Store.Timezone)
	if err != nil {
		loc = time.UTC
	}
	now := time.Now().In(loc)
	startText, endText := c.Query("start"), c.Query("end")
	if startText == "" {
		startText = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc).Format("2006-01-02")
	}
	if endText == "" {
		endText = now.Format("2006-01-02")
	}
	start, e1 := time.ParseInLocation("2006-01-02", startText, loc)
	last, e2 := time.ParseInLocation("2006-01-02", endText, loc)
	if e1 != nil || e2 != nil || last.Before(start) {
		h.Render.Error(c, 400, "Pilih periode tanggal yang valid. Tanggal akhir harus sama atau setelah tanggal awal.")
		return
	}
	method := c.Query("method")
	if method != "cash" && method != "noncash" {
		method = ""
	}
	var rateID uint64
	if value := c.Query("rate_id"); value != "" {
		rateID, err = strconv.ParseUint(value, 10, 64)
		if err != nil {
			h.Render.Error(c, 400, "Nama tarif tidak valid.")
			return
		}
	}
	rates, err := h.Repository.RateOptions(c.Request.Context(), actor.Store.ID)
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	_, offset := start.Zone()
	sign := "+"
	if offset < 0 {
		sign = "-"
		offset = -offset
	}
	zone := fmt.Sprintf("%s%02d:%02d", sign, offset/3600, offset%3600/60)
	summary, err := h.Repository.Summary(c.Request.Context(), actor.Store.ID, start, last.AddDate(0, 0, 1), zone, method, rateID)
	if err != nil {
		h.Render.ServerError(c, err)
		return
	}
	daily := DayPage{Total: len(summary.Days)}
	daily.Pages = (daily.Total + 19) / 20
	if daily.Pages < 1 {
		daily.Pages = 1
	}
	daily.Page, _ = strconv.Atoi(c.Query("daily_page"))
	if daily.Page < 1 {
		daily.Page = 1
	}
	if daily.Page > daily.Pages {
		daily.Page = daily.Pages
	}
	rowOffset := (daily.Page - 1) * 20
	endIndex := rowOffset + 20
	if endIndex > daily.Total {
		endIndex = daily.Total
	}
	daily.Items = summary.Days[rowOffset:endIndex]
	if daily.Total > 0 {
		daily.From = rowOffset + 1
		daily.To = endIndex
	}
	link := func(page int) string {
		values := url.Values{"start": {startText}, "end": {endText}, "method": {method}, "rate_id": {strconv.FormatUint(rateID, 10)}, "daily_page": {strconv.Itoa(page)}}
		return "/reports?" + values.Encode() + "#report-daily"
	}
	if daily.Page > 1 {
		daily.Previous = link(daily.Page - 1)
	}
	if daily.Page < daily.Pages {
		daily.Next = link(daily.Page + 1)
	}
	firstPage, lastPage := daily.Page-2, daily.Page+2
	if firstPage < 1 {
		firstPage = 1
	}
	if lastPage > daily.Pages {
		lastPage = daily.Pages
	}
	for page := firstPage; page <= lastPage; page++ {
		daily.Links = append(daily.Links, DayPageLink{Number: page, URL: link(page), Current: page == daily.Page})
	}
	todayDate := now.Format("2006-01-02")
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc).Format("2006-01-02")
	preset := ""
	if startText == todayDate && endText == todayDate {
		preset = "today"
	} else if startText == monthStart && endText == todayDate {
		preset = "month"
	}
	h.Render.HTML(c, 200, "reports", gin.H{"Title": "Laporan", "Preset": preset, "Summary": summary, "Daily": daily, "Start": startText, "End": endText, "Method": method, "RateID": rateID, "Rates": rates, "Period": start.Format("02 Jan 2006") + " - " + last.Format("02 Jan 2006"), "TodayDate": now.Format("2006-01-02"), "MonthStart": time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc).Format("2006-01-02")})
}
