# Arsitektur dan akses

## Batas aplikasi

Satu proses Go Gin melayani halaman HTML, asset statis, dan request form. Satu database MariaDB menyimpan semua store. Belum diperlukan microservice, SPA terpisah, atau API publik.

`internal/app` membangun koneksi database, repository, service, handler, dan router. Konfigurasi dibaca sekali saat startup. Dependency diteruskan melalui constructor; hindari koneksi database global.

## Pengguna dan multi-store

Kasir, SPV, admin, dan superadmin merupakan role untuk akun dalam tabel `users`. Data kasir tidak perlu disalin ke tabel akun terpisah. Pengguna dapat menjadi anggota beberapa store melalui `store_users`.

Assignment role dan permission langsung menggunakan ID membership `store_users`, sehingga orang yang sama bisa menjadi SPV di MK1 dan kasir di MK2. Superadmin adalah assignment role global yang dikelola terpisah, bukan nilai store wildcard.

Store aktif di session hanya pilihan UI. Middleware harus memvalidasi ulang akun aktif, store aktif, dan membership pada setiap request. Repository transaksi, tarif, dan laporan wajib menerima `store_id` yang telah divalidasi server. Pencarian berdasarkan ID tetap menggunakan kondisi `id = ? AND store_id = ?`.

Superadmin boleh mengelola semua store, tetapi transaksi dan laporan tetap menggunakan store yang dipilih secara eksplisit. Jangan mempercayai `store_id`, `cashier_id`, atau nominal dari hidden input.

## Role dan permission bergaya Spatie

Permission adalah kemampuan kecil dengan nama stabil, misalnya `parking.pay`. Role adalah kumpulan permission yang tersimpan di database. Pemeriksaan route memakai permission, bukan nama role, sehingga role baru dapat ditambahkan tanpa mengubah semua handler.

Permission efektif pengguna pada store aktif adalah gabungan permission dari role membership dan permission langsung membership. Superadmin global melewati pemeriksaan permission dengan kebijakan eksplisit. Tidak ada fitur deny pada rancangan awal.

| Permission | Kasir | SPV | Admin | Superadmin |
| --- | --- | --- | --- | --- |
| `dashboard.view` | Ya | Ya | Ya | Semua |
| `parking.view` | Ya | Ya | Ya | Semua |
| `parking.pay` | Ya | Ya | Ya | Semua |
| `parking.receipt.print` | Ya | Ya | Ya | Semua |
| `reports.view` | Tidak | Ya | Ya | Semua |
| `parkingrates.manage` | Tidak | Tidak | Ya | Semua |
| `users.manage` | Tidak | Tidak | Ya | Semua |
| `access.manage` | Tidak | Tidak | Tidak | Semua |
| `stores.manage` | Tidak | Tidak | Tidak | Semua |

Ini adalah usulan seed awal. Permission admin terbatas pada store tempat ia ditugaskan. Hanya superadmin mengatur definisi role, permission, dan assignment akses pada versi awal; `users.manage` tidak boleh dipakai untuk menaikkan hak akses sendiri.

## Pembayaran dan struk

Tarif dipilih dari data store aktif. Server mengambil nominal tarif dan menyimpan snapshot nama tarif, identitas store, dan identitas kasir pada transaksi agar cetak ulang tidak berubah ketika data master diedit.

Simpan transaksi dan nomor struk dalam satu transaksi database. Nomor struk harus unik per store; ID auto-increment atau counter database yang dikunci dapat menjadi sumber nomor, bukan `COUNT(*) + 1`. Gunakan kunci idempotensi unik per store untuk mencegah pembayaran ganda saat form dikirim ulang.

Nominal uang disimpan sebagai bilangan bulat rupiah. Tidak ada integrasi payment gateway pada struktur awal: pembayaran dikonfirmasi kasir. Cetak ulang tidak membuat transaksi baru. Struk menampilkan store, nomor struk, waktu, kasir, rincian tarif, nominal, dan status TERBAYAR.

Gunakan waktu UTC untuk penyimpanan dan tampilkan sesuai zona waktu store. Pengguna dan tarif dapat dinonaktifkan tanpa menghapus riwayat transaksi. Pembatalan/refund belum masuk lingkup awal.

## Keamanan implementasi

Password di-hash menggunakan algoritma password yang sesuai, session dirotasi saat login, cookie HttpOnly/SameSite dan Secure pada HTTPS, serta form perubahan data memakai CSRF token. Gunakan parameter SQL dan escaping bawaan HTML template. Setiap endpoint memeriksa permission dan scope store di server.

Pengujian integrasi utama: kasir MK1 tidak dapat membaca atau mencetak struk MK2, membership tidak dapat meningkatkan permission sendiri, serta pengiriman pembayaran berulang tidak membuat transaksi ganda.

## Fitur yang sudah tersedia

Login/logout, setup superadmin pertama melalui localhost, session database, CSRF, pembatasan percobaan login, pemeriksaan permission pada route, pilihan store aktif, dashboard, Store, Pengguna, serta Role & Permission sudah diimplementasikan. Menu lain menampilkan halaman "Segera hadir" dan tetap memeriksa permission di server.

Dashboard menampilkan data database tanpa transaksi contoh. Kasir hanya mendapatkan ringkasan transaksinya sendiri; permission `reports.view` membuka ringkasan seluruh transaksi pada store aktif. Penonaktifan akun atau membership diperiksa ulang setiap request. Tidak diperlukan migrasi baru di luar tujuh migrasi awal untuk fitur ini.

Modul Store mengikuti `handler → service → repository`. Pembuatan store dibatasi pada superadmin; baca/edit/status pada pengguna lain diperiksa berdasarkan permission `stores.manage` di store tujuan. Perubahan dan audit log disimpan atomik. Versi formulir memakai `updated_at` presisi mikrodetik, dengan row lock saat penyimpanan untuk mendeteksi perubahan bersamaan. Penonaktifan menghapus pilihan store dari session tanpa menghapus riwayat transaksi atau membership.

Modul Pengguna menyimpan profil global dalam `users`, sedangkan assignment tetap berada pada membership `store_users`. Admin hanya mengubah akun kasir satu store tanpa mengubah assignment dan tanpa memperoleh kemampuan yang tidak dimilikinya. Definisi akses global dan assignment hanya dikelola superadmin. Service memeriksa ulang kewenangan di dalam transaksi, menggunakan lock role superadmin sebagai urutan lock bersama untuk menjaga perubahan administratif dan keberadaan superadmin aktif. Pemeriksaan izin di dalam transaksi memakai koneksi transaksi yang sama.

HTTP handler pengelolaan role berada di `internal/modules/access/ui`, sedangkan model, pemeriksaan akses, dan service administratif berada di package `access`. Pemisahan ini menghindari ketergantungan melingkar dengan renderer yang menggunakan identitas pengguna. Halaman tanpa izin tetap menyediakan pilihan store dan logout bagi akun terautentikasi.
