# MBA HRIS API (Go)

Backend REST API berbasis **Go (Gin + GORM)** untuk aplikasi Android **MBA HRIS**.
API ini memakai **database existing milik aplikasi Laravel** (`mba_hris`) tanpa
mengubah skema apa pun. Lihat `API_BLUEPRINT_GO.md` sebagai *source of truth*.

> Status: **Fase 1 & 2 selesai** — bootstrap proyek, konfigurasi, koneksi database,
> helper envelope response, model GORM, endpoint health check, serta modul
> Autentikasi (JWT) dan middleware Auth/RBAC.

---

## 1. Tech Stack

| Komponen | Pilihan |
|---|---|
| Bahasa | Go 1.22+ |
| HTTP Framework | Gin (`github.com/gin-gonic/gin`) |
| ORM | GORM v2 (`gorm.io/gorm`) + driver MySQL & PostgreSQL |
| Auth | JWT HS256 (`github.com/golang-jwt/jwt/v5`) — access + refresh |
| Password | `golang.org/x/crypto/bcrypt` (kompatibel hash Laravel `$2y$`) |
| Validasi | `github.com/go-playground/validator/v10` |
| Konfigurasi | `github.com/joho/godotenv` + environment |
| Logging | `log/slog` (std) |
| CORS | `github.com/gin-contrib/cors` |

---

## 2. Struktur Folder

```
gohris/
├── cmd/api/main.go              # entrypoint + graceful shutdown
├── internal/
│   ├── config/config.go         # loader .env -> Config
│   ├── database/database.go     # koneksi GORM + connection pooling + Ping
│   ├── models/                  # GORM models (user, division, leave, password_reset_token)
│   ├── repository/              # akses data (user, token_store, password_reset)
│   ├── service/                 # aturan bisnis (auth_service)
│   │   └── leave/               # cuti: working_day, approval_chain, leave_service
│   ├── handler/                 # HTTP handler Gin (health, auth, leave, errors)
│   ├── middleware/              # recovery, request logger, CORS, auth (JWT), RBAC
│   ├── dto/                     # request/response DTO + tag `validate`
│   ├── router/router.go         # definisi rute /api/v1
│   └── utils/response.go        # envelope JSON standar + validator helper
├── pkg/
│   ├── jwt/  hash/  apperror/   # helper: token, bcrypt, error domain
│   └── pagination/              # helper pagination (Fase 3+)
├── migrations/                  # opsional; Go TIDAK menjalankan migrasi
├── .env.example
├── swagger.yaml                 # kontrak OpenAPI 3.0 (17 operasi + contoh)
├── postman_collection.json      # koleksi request siap dijalankan
├── ANDROID_INTEGRATION_GUIDE.md # panduan integrasi klien Android
├── go.mod
└── README.md
```

---

## 3. Prasyarat

- Go 1.22+ (proyek ini diuji dengan Go 1.27).
- MySQL (XAMPP) / PostgreSQL dengan database existing `mba_hris` (dari Laravel).

---

## 4. Konfigurasi

```powershell
Copy-Item .env.example .env
```

Sesuaikan kredensial database. Nilai default sudah menyesuaikan instalasi XAMPP
lokal:

```
DB_CONNECTION=mysql
DB_HOST=127.0.0.1
DB_PORT=3306
DB_DATABASE=mba_hris
DB_USERNAME=root
DB_PASSWORD=
JWT_SECRET="ubah-menjadi-secret-acak-yang-panjang-dan-aman"
AUTH_PASSWORD_MIN_LENGTH=8
AUTH_PASSWORD_RESET_EXPIRE_MINUTES=60
AUTH_PASSWORD_RESET_THROTTLE_SECONDS=60
HRIS_LEAVE_DEFAULT_QUOTA=12
HRIS_LEAVE_ALLOWED_MIMES=pdf,jpg,jpeg,png
HRIS_LEAVE_MAX_ATTACHMENT_KB=2048
HRIS_LEAVE_ATTACHMENT_PATH=storage/app/public
HRIS_ATTACHMENT_BASE_URL=http://localhost:8000/storage
```

Driver dapat diganti ke PostgreSQL dengan `DB_CONNECTION=postgres` (driver sudah
terpasang). Semua variabel lain didokumentasikan pada `.env.example`.

---

## 5. Menjalankan

```powershell
# unduh dependency
go mod download

# jalankan langsung
go run ./cmd/api

# atau build single binary
go build -o bin/api.exe ./cmd/api
.\bin\api.exe
```

Server default: `http://0.0.0.0:8080`.

---

## 6. Health Check

```
GET /api/v1/health
```

Respons sehat (HTTP 200):

```json
{
  "status": "success",
  "message": "Server dan database dalam kondisi sehat.",
  "data": {
    "app": "MBA HRIS API",
    "version": "1.0.0",
    "environment": "local",
    "server_status": "up",
    "go_version": "go1.27.4",
    "database": { "driver": "mysql", "status": "up" },
    "uptime_seconds": 12,
    "time": "2026-11-30T13:52:01+07:00"
  }
}
```

Bila koneksi database mati, endpoint mengembalikan **HTTP 503** dengan envelope
error dan `data.database.status = "down"`.

Contoh uji:

```powershell
curl.exe -i http://127.0.0.1:8080/api/v1/health
```

---

## 7. Modul Autentikasi (Fase 2)

Stateless (tanpa session/cookie), berbasis **JWT HS256**.

| Method | Path | Auth | Keterangan |
|---|---|---|---|
| POST | `/api/v1/auth/login` | Public | Body `{username, password, device_name?}` → access + refresh token + data user |
| POST | `/api/v1/auth/refresh` | Public | Body `{refresh_token}` → token baru (**rotasi**, token lama dicabut) |
| GET | `/api/v1/auth/me` | Bearer | Profil user + `roles[]`, `division`, `sub_division` |
| POST | `/api/v1/auth/logout` | Bearer | Body opsional `{refresh_token}` → cabut refresh token |
| PUT | `/api/v1/auth/password` | Bearer | Body `{current_password, password, password_confirmation}` → ganti password sendiri |
| POST | `/api/v1/auth/forgot-password` | Public (throttle 60s) | Body `{email}` → buat token reset (tanpa user-enumeration) |
| POST | `/api/v1/auth/reset-password` | Public | Body `{email, token, password, password_confirmation}` → set password baru |

**Keamanan**

- Access token umur 30 menit (claim `sub`, `roles`, `typ=access`).
- Refresh token umur 14 hari dengan `jti`; dirotasi tiap refresh sehingga token
  lama tidak dapat dipakai ulang.
- Password diverifikasi bcrypt `CompareHashAndPassword` → kompatibel dengan hash
  Laravel `$2y$` **maupun** `$2a$`.
- Kredensial salah / username tak dikenal → `401 UNAUTHENTICATED` dengan pesan
  seragam (tidak membocorkan keberadaan username). Akun nonaktif → `403 ACCOUNT_INACTIVE`.
- Body tidak valid → `422 VALIDATION_ERROR` dengan `errors` per-field (nama field
  mengikuti tag `json`).

**Modul Password** (meniru `PasswordController`, `PasswordResetLinkController`,
`NewPasswordController`, dan `config/auth.php` Laravel)

- Ganti password: `current_password` diverifikasi bcrypt; salah → `422` pada key
  `current_password` (setara rule `current_password`).
- Kebijakan password meniru `Password::defaults()`: minimal **8 karakter** dan
  `password_confirmation` harus sama; error konfirmasi muncul pada key `password`,
  sama seperti rule `confirmed`.
- Token reset: acak, **di-hash bcrypt** sebelum disimpan di tabel
  `password_reset_tokens` (satu token aktif per email), berlaku **60 menit**,
  sekali pakai, dan permintaan berulang dalam **60 detik** ditolak
  (`429 TOO_MANY_REQUESTS`).
- Reset berhasil juga mengisi `remember_token` (seperti `NewPasswordController`)
  dan dijalankan tanpa mengubah skema Laravel.
- `forgot-password` untuk email tak terdaftar tetap `200` (anti-enumerasi) —
  berbeda dari web Laravel yang menampilkan error pada field `email`.
- Endpoint `PUT /password`, `GET /me`, dan `POST /logout` wajib Bearer token.
  Modul auth tidak memiliki endpoint ber-RBAC (semua pengguna terautentikasi
  boleh mengubah password/profilnya sendiri); middleware `RequireRole` sudah
  tersedia & teruji untuk modul berikutnya.

**Middleware** (`internal/middleware`)

- `Auth(jwtManager)` — memvalidasi header `Authorization: Bearer <token>`, lalu
  menyisipkan `user_id`, `roles`, dan `claims` ke context request
  (baca via `middleware.GetUserID` / `GetRoles`).
- `RequireRole("super-admin", "admin")` — RBAC; dipasang **setelah** `Auth`.
  Peran yang tidak memenuhi → `403 FORBIDDEN`.

Contoh uji cepat:

```powershell
curl.exe -s -X POST http://127.0.0.1:8080/api/v1/auth/login `
  -H "Content-Type: application/json" `
  -d '{"username":"staff.infra","password":"rahasia123"}'
```

> **Catatan (Fase 8 – hardening):**
>
> - Daftar refresh token yang dicabut disimpan in-memory
>   (`repository.MemoryTokenStore`) agar tidak mengubah skema Laravel. Untuk
>   multi-instance/persisten, ganti ke Redis atau tabel `refresh_tokens` milik
>   Go — kontrak `repository.TokenStore` sudah disiapkan.
> - Rate-limit login (5/menit, blueprint §5.1) belum diaktifkan.
> - **Pengiriman email reset belum ada**: `forgot-password` menyimpan token ke
>   `password_reset_tokens`, tetapi belum mengirim email karena API Go belum
>   memiliki mailer. Token plain-text **tidak pernah** dikembalikan lewat API;
>   pada `LOG_LEVEL=debug` nilainya dicatat di log untuk pengujian lokal.
>   Pengiriman aktual dapat dilakukan aplikasi Laravel atau mailer Go pada fase
>   berikutnya.

---

## 8. Modul Leaves (Fase 4-5)

Seluruh endpoint memakai middleware `Auth`; sebagian dibatasi role (RBAC).

| Method | Path | Role | Keterangan |
|---|---|---|---|
| GET | `/api/v1/leaves/types` | Bearer | Jenis cuti aktif + `category`, `category_label`, `consumes_annual_quota` |
| GET | `/api/v1/leaves/balance?year=` | Bearer | Kuota cuti (dibuat otomatis bila belum ada) |
| GET | `/api/v1/leaves/colleagues` | Bearer | Rekan kerja (sub divisi, atau divisi bila sub divisi kosong) |
| GET | `/api/v1/leaves?status=&year=&page=&per_page=` | Bearer | Riwayat pengajuan milik sendiri + `meta` |
| POST | `/api/v1/leaves` | Bearer | `multipart/form-data`: `leave_type_id, start_date, end_date, reason, delegate_to_user_id?, attachment?` → `201` |
| GET | `/api/v1/leaves/{id}` | Bearer | Detail + `review_context` (bila menunggu keputusan Anda) |
| GET | `/api/v1/leaves/approvals?status=&search=&page=&per_page=` | approver + admin | Menunggu keputusan saya / yang pernah saya putuskan + `meta` |
| PATCH | `/api/v1/leaves/{id}/decide` | approver | `{status:"APPROVED"\|"REJECTED", notes?}` (alias `action`; `notes` wajib ≥ 5 karakter bila REJECTED) |
| GET | `/api/v1/leaves/all?...` | `super-admin`, `admin` | Rekap semua karyawan + `meta` |

Role approver: `manager`, `general-manager`, `general-manager-hc`, `direktur`.
Path statis (`types`, `balance`, `colleagues`, `approvals`, `all`) didaftarkan
**sebelum** `/:id` agar tidak tertangkap parameter.

**Aturan bisnis** (replikasi `app/Services/Leave/*`)

- **Hari kerja**: Sabtu & Minggu dikecualikan; total hari < 1 →
  `422` `LEAVE_PERIOD_INVALID`.
- **Rantai approval dinamis**: staff → Manager sub divisi → GM divisi → GM HC;
  manager → GM → GM HC; lainnya → GM HC → Direktur. Tahap yang tidak tersedia
  (atasan belum ditunjuk/nonaktif) **dilewati**; pemohon sendiri & duplikat
  dibuang; tanpa approver → `422` `APPROVAL_CHAIN_UNAVAILABLE`.
- **Submit** memvalidasi rentang tanggal, `start_date >= hari ini`, tumpang tindih
  dengan pengajuan aktif, `max_days_per_request`, lampiran wajib, dan — **hanya bila
  jenis cuti `consumes_annual_quota = true`** — sisa kuota
  (`422` `INSUFFICIENT_LEAVE_BALANCE`); lalu transaksi membuat `leave_requests` +
  `approval_histories(SUBMITTED)`. Lampiran dihapus bila transaksi gagal.
- **Decide** memakai `SELECT ... FOR UPDATE`: sudah diputuskan →
  `409` `LEAVE_ALREADY_DECIDED`; bukan approver tahap ini →
  `403` `UNAUTHORIZED_LEAVE_APPROVAL`. APPROVED non-final menaikkan `current_step`;
  APPROVED tahap akhir memotong kuota **hanya bila `consumes_annual_quota = true`**
  (mengunci baris `leave_balances`, cek ulang kuota, lalu `used_quota += n` dan
  `remaining_quota -= n` dengan ekspresi SQL atomik); jenis cuti lain langsung
  `APPROVED` tanpa menyentuh `leave_balances`.
- **Anti N+1**: relasi dimuat dengan `Preload` (pemohon+divisi+sub divisi, jenis
  cuti, approver aktif, pengganti tugas, seluruh riwayat) dan filter memakai
  subquery `IN`, sehingga jumlah query konstan per request.
- Lampiran disimpan pada disk `public` (path yang sama dengan Laravel melalui
  `HRIS_LEAVE_ATTACHMENT_PATH`) dengan nama acak 40 karakter + ekstensi.

> Filter `year` pada `/leaves/all` default ke **tahun berjalan** (mengikuti
> `LeaveAllController` Laravel).

---

## 9. Standar Response

Semua handler memakai helper di `internal/utils/response.go`
(lihat `API_BLUEPRINT_GO.md` §3):

- Sukses: `{ "status", "message", "data" }`
- List + pagination: `{ "status", "message", "data", "meta" }`
- Error validasi (422): `{ "status", "message", "errors" }`
- Error umum: `{ "status", "message", "errors": null, "error_code" }`

Kode error & status HTTP dimiliki oleh `pkg/apperror` (satu sumber kebenaran) dan
dipakai bersama `internal/utils`.

### 9.1 Dokumentasi API & alat bantu

| Berkas | Isi |
|---|---|
| `swagger.yaml` | Kontrak **OpenAPI 3.0.3** (23 path / 24 operasi) + contoh request & response; dapat diimpor ke Postman, Swagger UI, atau generator klien |
| `postman_collection.json` | Koleksi **Postman v2.1** (Bearer otomatis via collection variable + test script); impor lewat `Import → File` |
| `ANDROID_INTEGRATION_GUIDE.md` | Panduan klien Android: format tanggal ISO-8601, auto-refresh token (OkHttp `Authenticator`), unggah multipart, dan daftar kode HTTP/`error_code` |

---

## 10. Catatan Skema Database

- **Tanpa AutoMigrate**: API Go tidak pernah mengubah skema.
- Nama tabel/kolom tetap `snake_case`; **tanpa** soft delete (`deleted_at`).
- Password disimpan bcrypt (`json:"-"`), status selalu string **UPPERCASE**.
- `leave_requests.approver_ids` dipetakan sebagai `datatypes.JSON`.
- Role dibaca via join `roles` + `model_has_roles` (`model_type = 'App\\Models\\User'`),
  lihat `models.UserRoleNames`.
- `last_login_at` diperbarui memakai `UpdateColumn` agar `updated_at` milik
  Laravel tidak ikut berubah.
- **Login memakai `username`** (unik), bukan email. `users.email` kini **opsional**
  (`*string`, boleh `NULL`); `forgot-password`/`reset-password` tetap memakai email.
- `leave_types` memiliki `category` (slug `primary_health`/`family_special`/`civic_worship`)
  dan `consumes_annual_quota` — kuota tahunan (`leave_balances`) hanya dipotong untuk
  jenis cuti dengan `consumes_annual_quota = true`.
- **Tabel baru milik API Go** untuk notifikasi: `app_notifications` & `device_tokens`
  (lihat §11 dan `migrations/2026_12_01_000000_create_notification_tables.sql`).
  API Go **tidak pernah** mengubah tabel Laravel; pembuatan tabel ini bersifat manual
  atau opt-in lewat `NOTIFICATION_AUTO_MIGRATE=true` (khusus dev).

---

## 11. Modul Notifikasi (Fase 11)

Fitur penerima notifikasi dari Laravel + push ke aplikasi Android
(API_BLUEPRINT_GO.md §6.7).

| Method | Path | Auth | Keterangan |
|---|---|---|---|
| POST | `/api/v1/internal/notifications` | **Secret internal** | Penerima webhook dari Laravel → simpan riwayat + teruskan push (idempotent via `event_id`/`Idempotency-Key`) |
| GET | `/api/v1/notifications` | Bearer | Riwayat notifikasi milik user + `meta` |
| GET | `/api/v1/notifications/unread-count` | Bearer | Jumlah notifikasi belum dibaca |
| POST | `/api/v1/notifications/read-all` | Bearer | Tandai semua notifikasi sudah dibaca |
| PATCH | `/api/v1/notifications/{id}/read` | Bearer | Tandai satu notifikasi sudah dibaca |
| POST | `/api/v1/device-tokens` | Bearer | Daftarkan/segarkan FCM device token |
| DELETE | `/api/v1/device-tokens` | Bearer | Hapus FCM device token (mis. saat logout) |

- **Secret internal**: endpoint webhook diamankan oleh `LARAVEL_WEBHOOK_SECRET`
  (`Authorization: Bearer <secret>` atau header `X-Webhook-Secret`) — **bukan** JWT
  pengguna. Bila secret belum diisi, endpoint menolak semua permintaan (`503`).
- **Tabel milik Go** (tidak menyentuh tabel Laravel): `app_notifications` (riwayat)
  & `device_tokens` (token FCM per user) — lihat
  `migrations/2026_12_01_000000_create_notification_tables.sql`. Buat manual, atau
  set `NOTIFICATION_AUTO_MIGRATE=true` (khusus dev).
- **Default: mode in-app tanpa Firebase** (`NOTIFICATION_PUSH_ENABLED=false` &
  `FIREBASE_CREDENTIALS_PATH` kosong) — notifikasi tersimpan ke riwayat dan diambil
  Android via polling/badge. Tidak dibutuhkan akun Firebase.
- **Push FCM bersifat opsional**: aktifkan `NOTIFICATION_PUSH_ENABLED=true` + isi
  `FIREBASE_CREDENTIALS_PATH` (service account HTTP v1). Bila nonaktif, push
  dilewati (dicatat di log). Token tidak valid (`UNREGISTERED`) otomatis dihapus.
- Kegagalan push **tidak** menggagalkan penerimaan notifikasi (best-effort).
- Karena push nonaktif, Android memakai `GET /notifications` &
  `GET /notifications/unread-count` untuk daftar/badge (endpoint `device-tokens`
  menjadi opsional).

Contoh simulasi Laravel:

```powershell
curl.exe -s -X POST http://127.0.0.1:8080/api/v1/internal/notifications `
  -H "Content-Type: application/json" `
  -H "Authorization: Bearer dev-webhook-secret-123" `
  -H "Idempotency-Key: leave:9:APPROVED:1700000000" `
  --data-binary "@tmp\hook.json"
```

---

## 12. Roadmap

| Fase | Deliverable | Status |
|---|---|---|
| 1 | Bootstrap, config, DB, envelope response, health check | ✅ Selesai |
| 2 | Auth lengkap (login/refresh/logout/me + password reset) & middleware JWT/RBAC | ✅ Selesai |
| 3 | Dashboard, Profile, Organization (read) | ⏳ |
| 4 | Leaves: types, balance, colleagues, index, store, show | ✅ Selesai |
| 5 | Leaves: approvals, decide, all (admin) | ✅ Selesai |
| 6 | Users CRUD + validasi hierarki | ⏳ |
| 7 | Divisions & Sub-Divisions CRUD | ⏳ |
| 8 | Hardening: rate-limit, logging, Swagger | ⏳ |
| 11 | Notifikasi: webhook penerima Laravel + push FCM + endpoint in-app Android | ✅ Selesai |
#   g o h r i s m b a  
 