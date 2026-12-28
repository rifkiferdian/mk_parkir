package response

import (
	"fmt"
	"html/template"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"
	"mk_parkir_v2/internal/modules/access"
)

type Menu struct {
	Label, Path, Icon, Permission, Group, Description string
	Planned                                           bool
}

var Menus = []Menu{
	{"Dashboard", "/dashboard", "fa-chart-pie", "dashboard.view", "UTAMA", "Ringkasan operasional parkir Anda.", false},
	{"Pembayaran Parkir", "/parking/new", "fa-square-parking", "parking.pay", "UTAMA", "Terima pembayaran parkir dan cetak struk terbayar dalam satu alur singkat.", false},
	{"Shift Kasir", "/shifts", "fa-cash-register", "shifts.view", "UTAMA", "Buka, tutup, dan periksa serah terima kas kasir.", false},
	{"Riwayat Transaksi", "/parking", "fa-receipt", "parking.view", "UTAMA", "Cari transaksi dan cetak ulang struk pembayaran parkir.", false},
	{"Laporan", "/reports", "fa-chart-column", "reports.view", "UTAMA", "Pantau pendapatan berdasarkan tanggal, store, dan kasir.", false},
	{"Rekap Lintas Store", "/reports/stores", "fa-store", "reports.crossstore", "UTAMA", "Bandingkan pendapatan antar-store yang diizinkan.", false},
	{"Store", "/stores", "fa-store", "stores.manage", "MANAJEMEN", "Kelola MK1, MK2, dan store lainnya beserta identitas struk.", false},
	{"Tarif Parkir", "/parking-rates", "fa-tags", "parkingrates.manage", "MANAJEMEN", "Atur tarif setiap jenis kendaraan di masing-masing store.", false},
	{"Pengguna", "/users", "fa-user-group", "users.manage", "MANAJEMEN", "Kelola akun kasir, SPV, dan admin yang mengakses aplikasi.", false},
	{"Role & Permission", "/access", "fa-shield-halved", "access.manage", "MANAJEMEN", "Atur role, permission, dan hak akses pengguna per store.", false},
}

type Renderer struct{ AppName string }

func Identity(c *gin.Context) *access.Identity {
	value, ok := c.Get("identity")
	if !ok {
		return nil
	}
	identity, _ := value.(*access.Identity)
	return identity
}

func (r *Renderer) HTML(c *gin.Context, status int, name string, data gin.H) {
	if data == nil {
		data = gin.H{}
	}
	data["AppName"] = r.AppName
	data["CSRF"] = c.GetString("csrf")
	data["Path"] = c.Request.URL.Path
	if _, exists := data["NavPath"]; !exists {
		data["NavPath"] = c.Request.URL.Path
	}
	if identity := Identity(c); identity != nil {
		data["Identity"] = identity
		data["CashierMode"] = identity.CashierMode()
		data["HomePath"] = identity.HomePath()
		source := Menus
		if identity.CashierMode() {
			source = []Menu{{Label: "POS", Path: "/parking/new", Icon: "fa-square-parking", Permission: "parking.pay"}, {Label: "Shift Saya", Path: "/shifts", Icon: "fa-cash-register", Permission: "shifts.view"}}
			nav, _ := data["NavPath"].(string)
			if strings.HasPrefix(nav, "/parking") {
				data["NavPath"] = "/parking/new"
			} else if strings.HasPrefix(nav, "/shifts") {
				data["NavPath"] = "/shifts"
			}
		}
		var menu []Menu
		for _, item := range source {
			if item.Permission == "access.manage" && !identity.Superadmin {
				continue
			}
			if identity.Can(item.Permission) {
				menu = append(menu, item)
			}
		}
		data["Menus"] = menu
		location, _ := time.LoadLocation("Asia/Jakarta")
		if identity.Store != nil {
			if loc, err := time.LoadLocation(identity.Store.Timezone); err == nil {
				location = loc
			}
		}
		if location == nil {
			location = time.UTC
		}
		now := time.Now().In(location)
		data["Today"] = Date(now)
		data["Year"] = now.Year()
	}
	c.HTML(status, name, data)
}

func (r *Renderer) Error(c *gin.Context, status int, message string) {
	r.HTML(c, status, "error", gin.H{"Title": "Ada kendala", "Message": message})
}
func (r *Renderer) ServerError(c *gin.Context, err error) {
	log.Printf("request %s: %v", c.Request.URL.Path, err)
	r.Error(c, http.StatusInternalServerError, "Permintaan belum berhasil diproses. Silakan coba kembali.")
}

func Rupiah(value int64) string {
	str := fmt.Sprintf("%d", value)
	sign := ""
	if strings.HasPrefix(str, "-") {
		sign = "-"
		str = str[1:]
	}
	var b strings.Builder
	for i, r := range str {
		if i > 0 && (len(str)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	return "Rp " + sign + b.String()
}

func Date(t time.Time) string {
	months := []string{"Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}
	return fmt.Sprintf("%d %s %d", t.Day(), months[int(t.Month())-1], t.Year())
}
func Funcs() template.FuncMap {
	return template.FuncMap{
		"rupiah": Rupiah,
		"add":    func(a, b int) int { return a + b },
		"initials": func(name string) string {
			var result []rune
			for _, field := range strings.Fields(name) {
				for _, r := range field {
					result = append(result, unicode.ToUpper(r))
					break
				}
				if len(result) == 2 {
					break
				}
			}
			return string(result)
		},
		"firstName": func(name string) string {
			parts := strings.Fields(name)
			if len(parts) > 0 {
				return parts[0]
			}
			return "Pengguna"
		},
	}
}
