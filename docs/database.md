# Rancangan database awal

Migrasi SQL tersedia di `database/migrations` dan dijalankan melalui `go run ./cmd/migrate up`. Seluruh tabel menggunakan InnoDB dan utf8mb4. Kolom foreign key memiliki tipe yang sama dengan primary key tujuan. Target minimum MariaDB 10.11.

| Tabel | Isi utama |
| --- | --- |
| `stores` | ID, kode unik (MK1/MK2), nama, alamat, zona waktu, teks footer struk, status aktif |
| `users` | ID, nama, username unik, password_hash, status aktif, timestamps |
| `store_users` | ID, store_id, user_id, status aktif; unik (store_id, user_id) |
| `roles` | ID, nama unik, deskripsi; seed: kasir, spv, admin, superadmin |
| `permissions` | ID, nama unik, deskripsi |
| `role_permissions` | role_id, permission_id; primary key gabungan |
| `store_user_roles` | store_user_id, role_id; primary key gabungan |
| `store_user_permissions` | store_user_id, permission_id; primary key gabungan untuk akses langsung |
| `user_global_roles` | user_id, role_id; primary key gabungan; awalnya hanya role superadmin yang boleh dipasang |
| `sessions` | Hash token unik, user_id, active_store_id nullable, expires_at, timestamps |
| `parking_rates` | ID, store_id, nama tarif/jenis kendaraan, amount_rupiah, status aktif, timestamps |
| `parking_transactions` | ID, store_id, cashier_id, parking_rate_id, receipt_number, idempotency_key, amount_rupiah, status, paid_at, snapshot struk, timestamps |
| `audit_logs` | ID, store_id nullable, actor_id, action, entity_type, entity_id, metadata, created_at |

`cashier_id` menunjuk `users.id`. Hubungan kasir dan store diverifikasi pada saat transaksi dibuat. Snapshot struk menyimpan nama kasir, kode/nama/alamat store, footer, dan nama tarif yang berlaku saat pembayaran.

## Constraint dan indeks utama

- Unik `parking_transactions(store_id, receipt_number)`.
- Unik `parking_transactions(store_id, idempotency_key)`.
- Indeks laporan `parking_transactions(store_id, paid_at, id)` dan `parking_transactions(store_id, cashier_id, paid_at)`.
- Unik `parking_rates(store_id, id)` agar transaksi dapat menggunakan foreign key gabungan `(store_id, parking_rate_id)` ke tarif store yang sama.
- Indeks `sessions(expires_at)` untuk pembersihan session kedaluwarsa.
- Semua pivot menggunakan foreign key dan pasangan unik agar assignment tidak berulang.
- Foreign key data transaksi memakai RESTRICT untuk mencegah penghapusan data master yang sudah dipakai; penonaktifan menggantikan penghapusan.
- Validasi nominal tidak negatif dan status pembayaran pada aplikasi serta constraint database yang sesuai.

Assignment role global dan per-store diperiksa oleh service akses: role superadmin tidak boleh dipasang melalui membership store. Perubahan membership, role, permission, dan tarif dicatat pada audit log.

## Urutan migrasi yang disarankan

1. `000001_create_stores_and_users.up.sql` / `.down.sql`
2. `000002_create_access_tables.up.sql` / `.down.sql`
3. `000003_create_sessions.up.sql` / `.down.sql`
4. `000004_create_parking_rates.up.sql` / `.down.sql`
5. `000005_create_parking_transactions.up.sql` / `.down.sql`
6. `000006_create_audit_logs.up.sql` / `.down.sql`
7. `000007_seed_roles_and_permissions.up.sql` / `.down.sql`

Seed role dan permission idempoten berdasarkan nama. Akun superadmin pertama dibuat melalui formulir setup dengan kata sandi yang dipilih pengguna; tidak ada password default dalam repository.

Seed awal sudah tersedia dalam migrasi 7. Akun superadmin pertama dibuat melalui halaman `/setup` di localhost, hanya saat tabel pengguna kosong. Nilai role global yang diperbolehkan dan membership kasir aktif tetap perlu divalidasi service aplikasi. Foreign key tarif gabungan sudah menolak penggunaan tarif dari store lain. Semua tanggal menggunakan DATETIME(6); koneksi migrasi dan aplikasi mengatur zona waktu session ke UTC.
