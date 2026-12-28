package shift

import (
	"bytes"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/phpdave11/gofpdf"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"mk_parkir_v2/internal/http/response"
	"strconv"
	"time"
)

func (h *Handler) PrintTransactions(c *gin.Context) {
	actor := response.Identity(c)
	if actor == nil || !actor.Can("shifts.print") {
		h.fail(c, ErrForbidden)
		return
	}
	if actor.Store == nil {
		h.Render.Error(c, 400, "Pilih store terlebih dahulu.")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		h.fail(c, ErrNotFound)
		return
	}
	report, err := h.Service.TransactionReport(c.Request.Context(), actor, id)
	if err != nil {
		h.fail(c, err)
		return
	}
	loc, err := time.LoadLocation(report.Timezone)
	if err != nil {
		h.fail(c, err)
		return
	}
	data, err := transactionPDF(report, actor.User.Name, time.Now().In(loc), h.Render.AppName)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.Header("Content-Disposition", fmt.Sprintf("inline; filename=riwayat-shift-%d.pdf", id))
	c.Data(200, "application/pdf", data)
}
func transactionPDF(report TransactionReport, printedBy string, printedAt time.Time, appName string) ([]byte, error) {
	pdf := gofpdf.New("L", "mm", "A4", "")
	pdf.SetMargins(12, 12, 12)
	pdf.SetAutoPageBreak(false, 14)
	pdf.AddUTF8FontFromBytes("Go", "", goregular.TTF)
	pdf.AddUTF8FontFromBytes("Go", "B", gobold.TTF)
	pdf.SetTitle(fmt.Sprintf("Riwayat transaksi shift #%d", report.Shift.ID), true)
	pdf.SetAuthor(appName, true)
	pdf.SetCreationDate(printedAt)
	pdf.AliasNbPages("")
	widths := []float64{10, 58, 39, 65, 27, 42, 32}
	headers := []string{"No.", "Nomor struk", "Waktu pembayaran", "Tarif parkir", "Metode", "Nominal", "Status"}
	tableHeader := func() {
		pdf.SetFont("Go", "B", 9)
		pdf.SetFillColor(241, 245, 249)
		pdf.SetTextColor(71, 85, 105)
		pdf.SetDrawColor(203, 213, 225)
		for i, label := range headers {
			alignment := "L"
			if i == 5 {
				alignment = "R"
			}
			pdf.CellFormat(widths[i], 9, label, "B", 0, alignment, true, 0, "")
		}
		pdf.Ln(9)
	}
	status := "Berjalan"
	if report.Shift.Status == "closed" {
		status = "Menunggu pemeriksaan"
	} else if report.Shift.Status == "approved" {
		status = "Disetujui"
	}
	pdf.SetHeaderFunc(func() {
		pdf.SetXY(12, 10)
		pdf.SetFont("Go", "B", 14)
		pdf.SetTextColor(15, 23, 42)
		pdf.CellFormat(273, 8, fmt.Sprintf("Riwayat Transaksi Shift #%d", report.Shift.ID), "", 1, "L", false, 0, "")
		pdf.SetFont("Go", "", 9)
		pdf.SetTextColor(71, 85, 105)
		pdf.MultiCell(273, 5, report.StoreCode+" - "+report.StoreName, "", "L", false)
		pdf.MultiCell(273, 5, "Kasir: "+report.Shift.Cashier+" | Status: "+status, "", "L", false)
		pdf.Ln(3)
		if pdf.PageNo() > 1 {
			tableHeader()
		}
	})
	pdf.SetFooterFunc(func() {
		pdf.SetY(-11)
		pdf.SetFont("Go", "", 8)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(225, 5, "Zona waktu "+report.Timezone+" | Dicetak "+printedAt.Format("02/01/2006 15:04:05"), "", 0, "L", false, 0, "")
		pdf.CellFormat(48, 5, fmt.Sprintf("Halaman %d/{nb}", pdf.PageNo()), "", 0, "R", false, 0, "")
	})
	pdf.AddPage()
	pdf.SetFont("Go", "", 9)
	pdf.SetTextColor(71, 85, 105)
	closed := report.Shift.Closed
	if closed == "" {
		closed = "Masih berjalan"
	}
	pdf.MultiCell(273, 5, "Dibuka: "+report.Shift.Opened+" | Ditutup: "+closed, "", "L", false)
	pdf.MultiCell(273, 5, "Dicetak oleh: "+printedBy, "", "L", false)
	pdf.Ln(4)
	labels := []string{"Modal awal", "Tunai terbayar", "Non tunai terbayar", "Pendapatan", "Transaksi terbayar", "Transaksi batal"}
	values := []string{response.Rupiah(report.Shift.Opening), response.Rupiah(report.Shift.Cash), response.Rupiah(report.Shift.Noncash), response.Rupiah(report.Revenue), strconv.Itoa(report.Shift.Paid), strconv.Itoa(report.Shift.Cancelled)}
	x, y := pdf.GetXY()
	for i, label := range labels {
		pdf.SetXY(x+float64(i)*45.5, y)
		pdf.SetFont("Go", "", 8)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(45.5, 5, label, "", 0, "L", false, 0, "")
		pdf.SetXY(x+float64(i)*45.5, y+6)
		pdf.SetFont("Go", "B", 11)
		pdf.SetTextColor(15, 23, 42)
		pdf.CellFormat(45.5, 6, values[i], "", 0, "L", false, 0, "")
	}
	pdf.SetXY(12, y+18)
	if report.Shift.Counted != nil {
		pdf.SetFont("Go", "", 9)
		pdf.SetTextColor(71, 85, 105)
		pdf.MultiCell(273, 5, "Kas seharusnya: "+response.Rupiah(report.Shift.Expected)+" | Uang fisik saat tutup: "+response.Rupiah(*report.Shift.Counted)+" | Selisih: "+response.Rupiah(report.Shift.Difference), "", "L", false)
	}
	if report.Shift.ClosingNote != "" {
		pdf.SetFont("Go", "", 9)
		pdf.MultiCell(273, 5, "Catatan kasir: "+report.Shift.ClosingNote, "", "L", false)
	}
	if report.Shift.Status == "approved" {
		pdf.SetFont("Go", "", 9)
		pdf.MultiCell(273, 5, "Disetujui oleh: "+report.Shift.Approver+" | "+report.Shift.Approved, "", "L", false)
	}
	pdf.Ln(3)
	tableHeader()
	if len(report.Transactions) == 0 {
		pdf.SetFont("Go", "", 9)
		pdf.CellFormat(273, 12, "Belum ada transaksi pada shift ini.", "B", 1, "C", false, 0, "")
	}
	for index, item := range report.Transactions {
		pdf.SetFont("Go", "", 9)
		method := "Tunai"
		if item.Method == "noncash" {
			method = "Non tunai"
		}
		state := "Terbayar"
		if item.Status == "cancelled" {
			state = "Dibatalkan"
		}
		cells := []string{strconv.Itoa(index + 1), item.Number, item.Time, item.Rate, method, response.Rupiah(item.Amount), state}
		height := float64(9)
		for i, cell := range cells {
			lines := pdf.SplitText(cell, widths[i]-4)
			h := float64(len(lines))*4.5 + 4
			if h > height {
				height = h
			}
		}
		if pdf.GetY()+height > 195 {
			pdf.AddPage()
			pdf.SetFont("Go", "", 9)
		}
		rowY := pdf.GetY()
		rowX := float64(12)
		pdf.SetDrawColor(226, 232, 240)
		pdf.SetTextColor(51, 65, 85)
		if index%2 == 0 {
			pdf.SetFillColor(255, 255, 255)
		} else {
			pdf.SetFillColor(248, 250, 252)
		}
		pdf.Rect(12, rowY, 273, height, "F")
		for i, cell := range cells {
			pdf.SetXY(rowX+2, rowY+2)
			alignment := "L"
			if i == 5 {
				alignment = "R"
			}
			pdf.MultiCell(widths[i]-4, 4.5, cell, "", alignment, false)
			rowX += widths[i]
		}
		pdf.Line(12, rowY+height, 285, rowY+height)
		pdf.SetXY(12, rowY+height)
	}
	if pdf.GetY()+12 > 195 {
		pdf.AddPage()
	}
	pdf.Ln(3)
	pdf.SetFont("Go", "", 8)
	pdf.SetTextColor(100, 116, 139)
	pdf.MultiCell(273, 4, "Pendapatan dihitung dari transaksi terbayar. Nominal transaksi batal ditampilkan sebagai riwayat dan dikeluarkan dari pendapatan.", "", "L", false)
	var buffer bytes.Buffer
	if err := pdf.Output(&buffer); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}
