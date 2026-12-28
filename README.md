# MK Parkir

Aplikasi pembayaran parkir multi-store berbasis monolith Go Gin dan MariaDB. Login, pembuatan superadmin pertama, session database, dashboard, Store, Pengguna, serta Role & Permission sudah tersedia. Modul operasional berikutnya ditandai "Segera" pada menu.

## Alur utama

1. Kasir login dan memilih store yang boleh diakses, misalnya MK1 atau MK2.
2. Kasir memilih tarif parkir dan menerima pembayaran.
3. Aplikasi menyimpan transaksi berstatus terbayar dan menyediakan struk untuk dicetak ulang.

Tidak diperlukan pencatatan kendaraan masuk, durasi parkir, atau palang otomatis untuk kebutuhan awal ini.

## Stack

- Go + Gin: HTTP, routing, middleware, dan render HTML server-side.
- MariaDB: penyimpanan data, diakses melalui `database/sql` dengan driver MySQL.
- Go HTML templates: halaman aplikasi dalam satu monolith.
- Tailwind CLI: menghasilkan CSS lokal dari template.
- SweetAlert2: konfirmasi dan notifikasi antarmuka.
- Font Awesome: ikon antarmuka.
- Session cookie: autentikasi browser dengan session tersimpan di database.

## Struktur

```text
.
├── cmd/
│   ├── web/                    # Entry point aplikasi Gin
│   └── migrate/                # Entry point perintah migrasi dan seed
├── internal/
│   ├── app/                    # Merangkai dependency dan lifecycle aplikasi
│   ├── config/                 # Membaca dan memvalidasi konfigurasi
│   ├── database/               # Koneksi MariaDB dan helper transaksi database
│   ├── http/
│   │   ├── middleware/         # Session, CSRF, permission, dan konteks store
│   │   ├── router/             # Pendaftaran route seluruh modul
│   │   └── response/           # Respons error, redirect, dan render template
│   ├── modules/
│   │   ├── auth/               # Login, logout, password, session
│   │   ├── access/             # Role, permission, dan assignment per store
│   │   ├── user/               # Akun aplikasi; kasir adalah user dengan role kasir
│   │   ├── store/              # MK1, MK2, identitas dan konfigurasi struk
│   │   ├── parkingrate/        # Tarif parkir per store
│   │   ├── parking/            # Pembayaran, nomor struk, dan cetak ulang
│   │   ├── report/             # Rekap transaksi per store/kasir/tanggal
│   │   └── audit/              # Jejak perubahan dan tindakan penting
│   └── shared/
│       ├── money/              # Nominal rupiah integer, bukan float
│       ├── pagination/
│       └── validation/
├── database/
│   ├── migrations/             # SQL up/down dengan nomor urut
│   └── seeds/                  # Permission, role awal, dan akun bootstrap
├── web/
│   ├── templates/
│   │   ├── layouts/
│   │   ├── components/
│   │   ├── auth/
│   │   ├── dashboard/
│   │   ├── users/
│   │   ├── access/
│   │   ├── stores/
│   │   ├── parkingrates/
│   │   ├── parking/
│   │   ├── receipts/           # Template cetak, termasuk ukuran thermal
│   │   ├── reports/
│   │   └── errors/
│   ├── assets/
│   │   ├── css/input.css       # Sumber CSS Tailwind CLI
│   │   └── js/app.js           # Perilaku UI dan integrasi SweetAlert2
│   └── static/
│       ├── css/               # Hasil build Tailwind
│       ├── js/
│       ├── images/
│       └── vendor/            # Asset lokal SweetAlert2 / Font Awesome
├── tests/integration/         # Integrasi DB, isolasi store, dan otorisasi
├── docs/
│   ├── architecture.md
│   └── database.md
├── scripts/                  # Perintah development, build, dan migrasi
├── .env.example
└── .gitignore
```

## Pola file setiap modul

Tambahkan file saat fiturnya mulai dikerjakan:

```text
internal/modules/parking/
├── model.go            # Model dan tipe data domain
├── dto.go              # Input form dan data untuk tampilan
├── repository.go       # Query MariaDB
├── service.go          # Aturan bisnis dan batas transaksi database
├── handler.go          # Handler Gin
├── routes.go           # Route modul dan permission yang dibutuhkan
└── service_test.go     # Pengujian aturan bisnis
```

Alur pemanggilan: `router → middleware → handler → service → repository → MariaDB`. Hindari SQL di handler dan hindari memasukkan konteks HTTP Gin ke repository.

## Tahap implementasi berikutnya

1. Pengelolaan tarif parkir.
2. Pembayaran atomik dan cetak/cetak ulang struk terbayar.
3. Riwayat transaksi dan laporan terperinci.

Detail rancangan ada di [arsitektur](docs/architecture.md) dan [database](docs/database.md).

## Menjalankan migrasi

Gunakan Go 1.26 atau lebih baru dan MariaDB 10.11 atau lebih baru. Dari root proyek, salin konfigurasi lalu isi kredensial database:

```powershell
Copy-Item .env.example .env
```

Buat database melalui client MariaDB menggunakan akun yang berwenang:

```sql
CREATE DATABASE mk_parkir CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
```

Akun `DB_USER` membutuhkan akses DDL dan DML pada database tersebut. Jalankan:

```powershell
go run ./cmd/migrate up
go run ./cmd/migrate version
```

`up` menjalankan semua migrasi yang belum diterapkan, termasuk seed role/permission. Tidak membuat store atau akun dengan password default. Environment variable yang sudah ada mengalahkan nilai `.env`. SQL disertakan dalam binary menggunakan Go embed, dan versi migrasi disimpan pada `schema_migrations`.

Untuk membatalkan satu migrasi terakhir pada database development:

```powershell
go run ./cmd/migrate down
# Atau batalkan dua migrasi terakhir:
go run ./cmd/migrate down 2
```

Rollback menghapus data terkait. Rollback versi 7 menghapus role/permission awal beserta assignment-nya. DDL MariaDB tidak atomik untuk seluruh file: jika migrasi gagal, periksa dan perbaiki perubahan parsial serta status dirty pada `schema_migrations` sebelum melanjutkan. CLI sengaja tidak menyediakan perintah force/reset otomatis.

## Verifikasi

```powershell
go test ./...
go vet ./...
```

Untuk menguji SQL pada MariaDB, sediakan akun server test yang memiliki izin membuat dan menghapus database. Test membuat database unik sendiri, memeriksa migrasi naik/turun, seed, constraint antar-store, duplikasi pembayaran, dan snapshot struk, lalu menghapus database test tersebut.

```powershell
$env:MYSQL_TEST_DSN = 'test_user:test_password@tcp(127.0.0.1:3306)/'
go test ./tests/integration -v
Remove-Item Env:MYSQL_TEST_DSN
```

Tanpa `MYSQL_TEST_DSN`, pengujian integrasi dilewati. Untuk memakai kredensial dari `.env` secara eksplisit pada server lokal:

```powershell
$env:MK_PARKIR_TEST_LOCAL = '1'
go test ./... -count=1
Remove-Item Env:MK_PARKIR_TEST_LOCAL
```

Pengujian selalu membuat dan menghapus database sementara tersendiri. Database aplikasi tidak diubah. Selain SQL, test mencakup setup akun, login/logout, CSRF, pencabutan session, permission route, penonaktifan akun/membership, dan isolasi dashboard antar-store.

## Setup asset frontend

Gunakan Node.js 22 atau lebih baru. `package.json` dan `package-lock.json` tersedia sehingga instalasi bisa diulang dengan:

```powershell
npm ci
npm run build
```

`npm ci` memasang dependency dan menyalin SweetAlert2, CSS/webfont Font Awesome, serta JavaScript aplikasi ke `web/static`. `npm run build` juga menghasilkan `web/static/css/app.css` menggunakan Tailwind CLI. File hasil build tidak perlu dikomit.

Untuk development sehari-hari cukup jalankan `air`. Air menjalankan build asset sebelum membangun server, termasuk ketika template, CSS, atau JavaScript berubah. Tidak perlu terminal tambahan untuk `npm run dev` atau menjalankan `npm run assets` secara manual. Node.js/npm tetap dibutuhkan; jalankan `npm ci` sekali saat setup awal atau setelah dependency berubah.

Handler static Gin menyediakan asset lokal berikut untuk template:

```html
<link rel="stylesheet" href="/static/css/app.css">
<link rel="stylesheet" href="/static/vendor/fontawesome/css/all.min.css">
<script src="/static/vendor/sweetalert2/sweetalert2.all.min.js" defer></script>
<script src="/static/js/app.js" defer></script>
```

Setup CSS mengikuti [panduan resmi Tailwind CLI](https://tailwindcss.com/docs/installation/tailwind-cli).

Tema global menggunakan warna teks yang lebih jelas, permukaan putih/abu-abu netral, dan aksen oranye. Ukuran teks, komponen, dan layout tetap mengikuti desain awal. Warna utama tersedia pada variabel `:root` di `web/assets/css/input.css`; warna tombol SweetAlert mengikuti variabel `--orange`. Halaman Store memakai tema yang sama melalui `web/assets/css/store.css`.

## Menjalankan server dengan Air

Install mengikuti [panduan resmi Air](https://github.com/air-verse/air):

```powershell
go install github.com/air-verse/air@latest
air -v
```

Jika `air` belum dikenali pada PowerShell, tambahkan folder binary Go ke PATH terminal saat ini:

```powershell
$env:Path += ";$(go env GOPATH)\bin"
```

Konfigurasi `.air.toml` sudah tersedia, jadi tidak perlu menjalankan `air init` lagi. Dari root proyek, jalankan:

```powershell
air
```

Buka http://localhost:8080 (sesuaikan dengan `HTTP_ADDR` di `.env`, misalnya http://localhost:8085 jika bernilai `:8085`). Air otomatis menjalankan `npm run build`, membangun binary Go, lalu menjalankan server. Perubahan Go, HTML, CSS, JavaScript, atau `.env` akan memicu build ulang. Browser dapat di-refresh manual. Hentikan dengan Ctrl+C.

Pada Windows Air menghasilkan `tmp/main.exe`; pada Linux/macOS `tmp/main`. Folder `node_modules` dan hasil build asset diabaikan untuk menghindari restart berulang.

## Login pertama dan dashboard

1. Pastikan `.env` sesuai dan migrasi sudah sampai versi 7 (`go run ./cmd/migrate up`).
2. Jalankan `air`, lalu buka alamat aplikasi melalui `localhost` di komputer server.
3. Jika belum ada pengguna, aplikasi mengarahkan ke `/setup`. Isi nama, username, kata sandi minimal 6 karakter, dan konfirmasinya. Setup hanya dibuka melalui loopback/localhost dan otomatis ditutup setelah akun pertama dibuat.
4. Masuk melalui `/login` dengan akun tersebut. Tidak ada username/password default.
5. Dashboard menampilkan pendapatan hari ini, jumlah transaksi, kasir aktif, store yang dapat diakses, aktivitas 7 hari, komposisi tarif, dan transaksi terakhir. Jika belum ada store/transaksi, tampilan menampilkan kondisi kosong tanpa data contoh.

Menu disaring menggunakan permission dari database. Superadmin global dapat melihat seluruh menu. Kasir melihat ringkasan transaksinya sendiri; pengguna dengan `reports.view` melihat ringkasan seluruh transaksi store aktif. Pilihan store dibatasi membership aktif (atau seluruh store aktif untuk superadmin). Penggantian store disimpan pada session dan divalidasi server.

Menu yang sudah disiapkan: **Dashboard**, **Pembayaran Parkir**, **Riwayat Transaksi**, **Laporan**, **Store**, **Tarif Parkir**, **Pengguna**, **Role & Permission**. Login/dashboard, penggantian store, Store, Pengguna, dan Role & Permission sudah dapat digunakan. Menu lain masih berupa informasi fitur yang direncanakan.

Session berlaku sesuai `SESSION_TTL_HOURS`; token cookie acak disimpan sebagai hash di database. Password memakai bcrypt, semua POST memakai CSRF token dan pemeriksaan origin, serta percobaan login dibatasi 5 kali per IP dalam 15 menit. Rate limit tersimpan di memori proses dan reset ketika server restart. Untuk HTTPS production gunakan `APP_ENV=production` dan `SESSION_SECURE=true`.

## Modul Store

Jalankan `air`, masuk sebagai superadmin, lalu buka **Store** di sidebar atau `/stores`. Modul ini menggunakan tabel yang sudah ada sehingga tidak memerlukan migrasi baru.

- Daftar store dengan pencarian kode/nama/alamat, filter aktif/nonaktif, ringkasan jumlah store, dan pagination 10 baris.
- Tambah dan edit kode unik (misalnya MK1/MK2), nama, alamat, zona waktu WIB/WITA/WIT, footer struk opsional, dan status operasional.
- Pratinjau identitas pada struk diperbarui saat mengetik. Nominal pada pratinjau merupakan ilustrasi.
- Aktif/nonaktif melalui konfirmasi SweetAlert2. Store nonaktif dikeluarkan dari pilihan store, dan pilihan session yang menggunakan store itu dikosongkan. Data membership, tarif, dan transaksi tidak dihapus.
- Perubahan tersimpan bersama audit log dalam satu transaksi database. Form yang sudah tertinggal dari perubahan pengguna lain akan ditolak agar tidak menimpa data terbaru.

Role bawaan yang memiliki pengelolaan store adalah superadmin. Pembuatan store baru khusus superadmin global. Jika permission `stores.manage` diberikan pada membership pengguna di masa depan, daftar dan perubahan store tetap dibatasi pada store yang memiliki permission tersebut; membership saja tidak cukup. Semua endpoint POST juga memakai CSRF.

Halaman utama: `GET /stores`, `GET /stores/new`, `GET /stores/:id/edit`. Penyimpanan: `POST /stores`, `POST /stores/:id`, `POST /stores/:id/status`. Assignment pengguna tersedia pada modul Pengguna; pengelolaan tarif menjadi tahap berikutnya.

## Modul Pengguna

Buka **Pengguna** di sidebar (`/users`). Tersedia pencarian nama/username, filter status dan store, pagination, tambah/edit profil, penggantian kata sandi, serta aktif/nonaktif akun. Kata sandi minimal **6 karakter**, di-hash memakai bcrypt, dan tidak disimpan dalam audit log. Kosongkan kedua kolom kata sandi saat edit untuk mempertahankan kata sandi lama. Mengubah kata sandi atau menonaktifkan akun mencabut seluruh session pengguna tersebut.

Superadmin dapat memilih store dan role awal saat membuat akun. Untuk store tambahan, klik **Akses → Tambah store**, pilih role dan permission langsung, lalu simpan. Setiap store dapat memiliki beberapa role dan permission langsung yang berbeda. Nonaktifkan penugasan untuk menghentikan akses hanya pada store tersebut.

Admin store dengan `users.manage` dapat membuat akun pada store aktif tanpa memberi role sendiri. Role awal akun tersebut ditentukan superadmin. Admin dapat mengubah profil/kata sandi/status akun kasir satu store jika kemampuan target tidak melebihi kemampuan admin itu sendiri. Akun lintas store, pengelola akses, dan akun global ditangani superadmin. Pengguna tidak dapat menonaktifkan akun sendiri; superadmin tidak dapat mencabut akses global akun sendiri. Perubahan akun juga menjaga setidaknya satu superadmin aktif.

## Modul Role & Permission

Buka **Role & Permission** di sidebar (`/access`) sebagai superadmin. Tab **Role** menampilkan role bawaan dan kustom, jumlah permission, serta jumlah penugasan. Role dapat ditambah dan permission-nya dipilih per kelompok; tombol **Pilih semua** dan jumlah pilihan membantu pengisian. Perubahan role langsung berlaku pada penugasannya tanpa harus login ulang.

Tab **Permission** (`/access/permissions`) menyediakan katalog per modul, pencarian, tambah, dan edit definisi akses. Gunakan nama seperti `reports.export`. Definisi permission baru tidak otomatis membuat fitur operasional baru. Role kustom dan permission kustom dapat dihapus jika tidak sedang digunakan. Nama role/permission bawaan dilindungi, sedangkan deskripsi dan permission role store bawaan dapat disesuaikan. Role `superadmin` tetap merupakan role global yang memiliki semua kemampuan, termasuk permission baru.

Pengelolaan definisi akses dan assignment dilakukan hanya oleh superadmin global, termasuk ketika `access.manage` ada pada role store. Ini mencegah pemberian izin global dari assignment lokal. Seluruh perubahan akun, role, permission, dan penugasan menggunakan CSRF, pemeriksaan izin server, versi formulir untuk perubahan bersamaan, dan audit log dalam transaksi database. Tidak diperlukan migrasi tambahan di luar versi 7.
