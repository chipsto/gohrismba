# API_BLUEPRINT_GO.md

Blueprint REST API berbasis **Go** untuk frontend **Android** dari aplikasi **MBA HRIS** (Laravel).
Dokumen ini adalah *source of truth* arsitektur, skema data, kontrak response, alur keamanan,
dan daftar endpoint — **tanpa mengubah skema database existing**.

> Status: DRAFT untuk direview. Belum ada kode aplikasi yang ditulis.

---

## 0. Ringkasan & Ruang Lingkup

- Aplikasi existing: Laravel 13, Blade (server-rendered), autentikasi session + Sanctum stateful.
- Kebutuhan baru: satu backend JSON untuk aplikasi Android native.
- Prinsip desain:
  1. **Reuse database existing** (nama tabel/kolom/wilayah PHP-nya tetap sama).
  2. **Tanpa breaking change** pada aplikasi web Laravel yang berjalan.
  3. **Satu sumber aturan bisnis** (approval chain, hari kerja, kuota) yang dipindahkan ke Go
     mengikuti perilaku `app/Services/Leave/*` dan `app/Providers/AppServiceProvider.php`.
  4. API **stateless** berbasis token (bukan cookie session).

Modul yang akan diekspos: Auth, Profile, Dashboard, Users (termasuk data karyawan/HR lengkap),
Divisions, Sub-Divisions, Organization, Leaves (termasuk approval & rekap), dan
Master Jenis Cuti (`leave_types`).

> **Pembaruan terbaru (sinkron dengan web Laravel):**
> 1. `users` kini menyimpan data karyawan lengkap: identitas pribadi, kepegawaian, kompensasi/pajak/payroll,
>    waktu kerja, riwayat karier & arsip dokumen (KTP, KK, ijazah, kontrak, foto).
> 2. `leave_types` memiliki kolom `category` dan `consumes_annual_quota`.
>    Master jenis cuti dapat dikelola (CRUD) dari web admin dan harus tersedia untuk aplikasi Android.
> 3. Kuota cuti tahunan (`leave_balances`) hanya dipotong oleh jenis cuti dengan
>    `consumes_annual_quota = true` (mis. Cuti Tahunan). Cuti sakit/melahirkan/duka/dsb. tidak memotong kuota tahunan.
> 4. **Login memakai `username`** (bukan email). Kolom `users.username` unik; kolom `users.email` kini **opsional**.
>    Data user dari sistem absensi lama (`db_absensi_mba.tuser`) dapat diimpor ke tabel `users`
>    melalui `php artisan users:import-legacy`; password seluruh hasil impor di-reset ke bcrypt default `12345`.
> 5. `users` memiliki kolom tambahan hasil impor absensi: `employee_type`, `kode_unor`, `id_project`,
>    `id_client`, `id_lokasi`, `legacy_group`, dan `is_coordinator`.
> 6. **Notifikasi aplikasi (push)** dikirim saat siklus persetujuan cuti berakhir: `leave.approved`
>    (approval komplit) dan `leave.rejected` (ditolak) — keduanya ke **pemohon**. Kontraknya di **§6.7**.

---

## 1. Arsitektur & Tech Stack

| Komponen | Pilihan | Alasan |
|---|---|---|
| Bahasa | Go 1.22+ | Performa, single binary, mudah deploy |
| HTTP Framework | **Gin** (`github.com/gin-gonic/gin`) | Middleware matang, dokumentasi luas, binding/validasi mudah |
| ORM | **GORM v2** (`gorm.io/gorm`, `gorm.io/driver/mysql`) | Migrasi dari Eloquent relatif intuitif |
| Auth | **JWT** (`github.com/golang-jwt/jwt/v5`) Access + Refresh | Stateless, cocok untuk Android |
| Password | `golang.org/x/crypto/bcrypt` | Kompatibel dengan hash Laravel (`$2y$`) |
| Validasi | `github.com/go-playground/validator/v10` | Meniru aturan FormRequest Laravel |
| Konfigurasi | `github.com/spf13/viper` + env | Mirip `.env` |
| Logging | `log/slog` (std) | Ringan |
| CORS | `github.com/gin-contrib/cors` | Untuk emulator/WebView |
| Docs | `swaggo/swag` (Swagger/OpenAPI) — opsional | Kontrak untuk tim Android |

### 1.1 Struktur Folder (Layered / Clean Architecture)

```
mbahris-api/
├── cmd/
│   └── api/
│       └── main.go                 # entrypoint, wiring router & dependency
├── internal/
│   ├── config/
│   │   └── config.go               # load env (DSN, JWT secret, TTL, dll)
│   ├── models/                     # GORM models (mapping tabel Laravel)
│   │   ├── user.go
│   │   ├── division.go
│   │   ├── sub_division.go
│   │   ├── leave_type.go
│   │   ├── leave_balance.go
│   │   ├── leave_request.go
│   │   ├── approval_history.go
│   │   └── rbac.go                 # roles, model_has_roles (read-only)
│   ├── repository/                 # akses data (query GORM)
│   ├── service/                    # aturan bisnis
│   │   ├── auth_service.go
│   │   ├── user_service.go
│   │   ├── organization_service.go
│   │   └── leave/
│   │       ├── leave_service.go
│   │       ├── approval_chain.go   # setara LeaveApprovalChain.php
│   │       └── working_day.go      # setara WorkingDayCalculator.php
│   ├── handler/                    # HTTP handler Gin (per modul)
│   │   ├── auth_handler.go
│   │   ├── profile_handler.go
│   │   ├── dashboard_handler.go
│   │   ├── user_handler.go
│   │   ├── division_handler.go
│   │   ├── sub_division_handler.go
│   │   ├── organization_handler.go
│   │   └── leave_handler.go
│   ├── middleware/
│   │   ├── auth.go                 # verifikasi JWT (Bearer)
│   │   ├── role.go                 # RBAC (RequireRole / RequireGate)
│   │   ├── request_logger.go
│   │   └── recovery.go
│   ├── dto/                        # request/response DTO + validator
│   └── router/
│       └── router.go               # definisi semua route /api/v1
├── pkg/
│   ├── response/                   # envelope JSON seragam (lihat §3)
│   ├── jwt/                        # sign/verify access & refresh token
│   ├── hash/                       # bcrypt helper
│   ├── pagination/                 # helper meta pagination
│   └── apperror/                   # error domain (kode + HTTP status)
├── migrations/                     # (opsional) golang-migrate, searah Laravel
├── .env.example
├── go.mod
└── README.md
```

### 1.2 Alur Dependency

`handler → service → repository → models(GORM)`.
Handler **hanya** menangani HTTP (bind, validasi bentuk, panggil service, format response).
Service memegang aturan bisnis & transaksi (`gorm.Transaction`). Repository murni query.

---

## 2. Skema Database (Mapping untuk GORM)

> **Aturan emas:** API Go **membaca/menulis tabel yang sama** dengan Laravel.
> Tidak ada perubahan kolom pada tabel existing. Nama tabel & kolom tetap `snake_case`.

| Tabel | Dipakai oleh | Aksi API |
|---|---|---|
| `users` | Auth, Users, Leaves | CRUD (termasuk kolom data karyawan/HR) |
| `divisions` | Organization | CRUD |
| `sub_divisions` | Organization | CRUD |
| `leave_types` | Leaves, Master Jenis Cuti | Read + **CRUD** (admin) |
| `leave_balances` | Leaves | Read/Update (kuota) |
| `leave_requests` | Leaves | CRUD (submit/decide) |
| `approval_histories` | Leaves | Read/Create |
| `roles`, `model_has_roles`, `permissions`, `role_has_permissions`, `model_has_permissions` | RBAC (Spatie) | **Read-only** |
| `password_reset_tokens` | Auth (reset password) | Read/Write |
| `personal_access_tokens` | (Laravel Sanctum) | Tidak dipakai Go (digantikan JWT) |
| `sessions`, `cache`, `jobs` | Framework | Tidak dipakai Go |

### 2.1 Model GORM (contoh inti)

```go
// internal/models/user.go
type User struct {
    ID              uint64     `gorm:"primaryKey;column:id"`
    Name            string     `gorm:"column:name"`
    Username        *string    `gorm:"column:username;uniqueIndex"` // login
    Email           *string    `gorm:"column:email;uniqueIndex"`    // opsional
    EmailVerifiedAt *time.Time `gorm:"column:email_verified_at"`
    Password        string     `gorm:"column:password"`      // bcrypt
    RememberToken   *string    `gorm:"column:remember_token"`
    DivisionID      *uint64    `gorm:"column:division_id"`
    SubDivisionID   *uint64    `gorm:"column:sub_division_id"`
    Position        *string    `gorm:"column:position"`
    Phone           *string    `gorm:"column:phone"`
    IsActive        bool       `gorm:"column:is_active;index"`
    LastLoginAt     *time.Time `gorm:"column:last_login_at"`

    // Hasil impor dari database absensi lama (db_absensi_mba.tuser).
    EmployeeType  *uint8  `gorm:"column:employee_type"` // 1:employee, 3:manpower
    KodeUnor      *string `gorm:"column:kode_unor;index"`
    IdProject     *uint64 `gorm:"column:id_project"`
    IdClient      *uint64 `gorm:"column:id_client"`
    IdLokasi      *uint64 `gorm:"column:id_lokasi;index"`
    LegacyGroup   *uint8  `gorm:"column:legacy_group"` // 1,2,3,4,10
    IsCoordinator bool    `gorm:"column:is_coordinator"`

    // Identitas & data pribadi.
    EmployeeID             *string    `gorm:"column:employee_id;uniqueIndex"`
    PlaceOfBirth           *string    `gorm:"column:place_of_birth"`
    DateOfBirth            *time.Time `gorm:"column:date_of_birth;type:date"`
    Gender                 *string    `gorm:"column:gender"`          // male|female
    MaritalStatus          *string    `gorm:"column:marital_status"`  // single|married|divorced|widowed
    AddressKtp             *string    `gorm:"column:address_ktp"`
    AddressDomicile        *string    `gorm:"column:address_domicile"`
    EmergencyContactName   *string    `gorm:"column:emergency_contact_name"`
    EmergencyContactPhone  *string    `gorm:"column:emergency_contact_phone"`
    EmergencyContactRel    *string    `gorm:"column:emergency_contact_relation"`

    // Kepegawaian & struktur organisasi.
    WorkLocation       *string    `gorm:"column:work_location"`
    SupervisorID       *uint64    `gorm:"column:supervisor_id"`
    JoinDate           *time.Time `gorm:"column:join_date;type:date"`
    EmploymentStatus   *string    `gorm:"column:employment_status;index"` // permanent|contract|probation|intern
    ContractEndDate    *time.Time `gorm:"column:contract_end_date;type:date"`

    // Kompensasi, pajak & payroll.
    BaseSalary         *float64 `gorm:"column:base_salary;type:decimal(15,2)"`
    FixedAllowance     *float64 `gorm:"column:fixed_allowance;type:decimal(15,2)"`
    Deduction          *float64 `gorm:"column:deduction;type:decimal(15,2)"`
    BankName           *string  `gorm:"column:bank_name"`
    BankAccountNumber  *string  `gorm:"column:bank_account_number"`
    BankAccountName    *string  `gorm:"column:bank_account_name"`
    Npwp               *string  `gorm:"column:npwp"`
    BpjsKesehatan      *string  `gorm:"column:bpjs_kesehatan_number"`
    BpjsKetenagakerjaan *string `gorm:"column:bpjs_ketenagakerjaan_number"`

    // Kehadiran, cuti & waktu kerja.
    WorkSchedule       *string `gorm:"column:work_schedule"`
    WeeklyWorkDays     *uint8  `gorm:"column:weekly_work_days"`

    // Riwayat karier, kinerja & dokumen.
    EducationLevel        *string  `gorm:"column:education_level"`
    EducationMajor        *string  `gorm:"column:education_major"`
    EducationInstitution  *string  `gorm:"column:education_institution"`
    GraduationYear        *uint16  `gorm:"column:graduation_year"`
    Certifications        *string  `gorm:"column:certifications"`
    CareerHistory         *string  `gorm:"column:career_history"`
    DisciplineNotes       *string  `gorm:"column:discipline_notes"`
    KpiScore              *float64 `gorm:"column:kpi_score;type:decimal(5,2)"`
    DocumentKtpUrl        *string  `gorm:"column:document_ktp_url"`
    DocumentKkUrl         *string  `gorm:"column:document_kk_url"`
    DocumentIjazahUrl     *string  `gorm:"column:document_ijazah_url"`
    DocumentContractUrl   *string  `gorm:"column:document_contract_url"`
    PhotoUrl              *string  `gorm:"column:photo_url"`

    CreatedAt       time.Time  `gorm:"column:created_at"`
    UpdatedAt       time.Time  `gorm:"column:updated_at"`

    Division    *Division    `gorm:"foreignKey:DivisionID"`
    SubDivision *SubDivision `gorm:"foreignKey:SubDivisionID"`
    Supervisor  *User        `gorm:"foreignKey:SupervisorID"`
}


func (User) TableName() string { return "users" }
```

```go
// internal/models/leave_request.go (ringkas)
type LeaveRequest struct {
    ID                uint64         `gorm:"primaryKey;column:id"`
    UserID            uint64         `gorm:"column:user_id"`
    LeaveTypeID       uint64         `gorm:"column:leave_type_id"`
    StartDate         time.Time      `gorm:"column:start_date;type:date"`
    EndDate           time.Time      `gorm:"column:end_date;type:date"`
    TotalDays         uint16         `gorm:"column:total_days"`
    Reason            string         `gorm:"column:reason"`
    AttachmentURL     *string        `gorm:"column:attachment_url"`
    DelegateToUserID  *uint64        `gorm:"column:delegate_to_user_id"`
    Status            string         `gorm:"column:status;size:20;default:PENDING"` // PENDING|APPROVED|REJECTED|CANCELLED
    CurrentApproverID *uint64        `gorm:"column:current_approver_id"`
    ApproverIDs       datatypes.JSON `gorm:"column:approver_ids"` // array[int]
    CurrentStep       uint8          `gorm:"column:current_step"`
    TotalSteps        uint8          `gorm:"column:total_steps"`
    DecidedAt         *time.Time     `gorm:"column:decided_at"`
    CreatedAt         time.Time      `gorm:"column:created_at"`
    UpdatedAt         time.Time      `gorm:"column:updated_at"`
}

func (LeaveRequest) TableName() string { return "leave_requests" }
```

```go
// internal/models/leave_type.go
type LeaveType struct {
    ID                   uint64  `gorm:"primaryKey;column:id"`
    Name                 string  `gorm:"column:name"`
    Code                 string  `gorm:"column:code;size:30;uniqueIndex"`
    Category             *string `gorm:"column:category;size:50"` // primary_health|family_special|civic_worship
    Description          *string `gorm:"column:description"`
    MaxDaysPerRequest    *uint16 `gorm:"column:max_days_per_request"`
    RequiresAttachment   bool    `gorm:"column:requires_attachment"`
    ConsumesAnnualQuota  bool    `gorm:"column:consumes_annual_quota"`
    IsActive             bool    `gorm:"column:is_active"`
    CreatedAt            time.Time `gorm:"column:created_at"`
    UpdatedAt            time.Time `gorm:"column:updated_at"`
}

func (LeaveType) TableName() string { return "leave_types" }
```

**Jenis cuti bawaan (hasil seeding web Laravel, 15 jenis):**

| Kode | Kategori | Maks hari | Potong kuota tahunan | Wajib lampiran |
|---|---|---|---|---|
| `ANNUAL` | primary_health | 12 | ya | tidak |
| `SABBATICAL` | primary_health | 30 | tidak | tidak |
| `JOINT` | primary_health | — | tidak | tidak |
| `SICK` | primary_health | — | tidak | ya |
| `MENSTRUAL` | primary_health | 2 | tidak | tidak |
| `MATERNITY` | primary_health | 90 | tidak | ya |
| `MISCARRIAGE` | primary_health | 45 | tidak | ya |
| `PATERNITY` | family_special | 3 | tidak | tidak |
| `SPOUSE_MISCARRIAGE` | family_special | 2 | tidak | tidak |
| `MARRIAGE` | family_special | 3 | tidak | ya |
| `CHILD_CEREMONY` | family_special | 2 | tidak | tidak |
| `BEREAVEMENT` | family_special | 2 | tidak | tidak |
| `BEREAVEMENT_HOUSEHOLD` | family_special | 1 | tidak | tidak |
| `UNPAID` | family_special | 5 | tidak | tidak |
| `CIVIC_DUTY` | civic_worship | — | tidak | ya |


Model lain: `Division`, `SubDivision`, `LeaveType`, `LeaveBalance`, `ApprovalHistory`
mengikuti kolom migrasi Laravel (lihat `database/migrations/2026_11_27_*`).

### 2.2 RBAC — cara membaca role tanpa menyentuh tabel

Laravel (Spatie) menyimpan role di `roles` + pivot `model_has_roles`
(`model_type = 'App\\Models\\User'`, `model_id`, `role_id`). API Go:

```sql
SELECT r.name FROM roles r
JOIN model_has_roles mhr ON mhr.role_id = r.id
WHERE mhr.model_type = 'App\\Models\\User' AND mhr.model_id = ?;
```

Role valid (dari `App\Enums\RoleName`):
`super-admin`, `admin`, `general-manager`, `general-manager-hc`, `manager`, `staff`, `direktur`.

### 2.3 Catatan Kompatibilitas

- **Password**: Laravel memakai bcrypt (`$2y$...`). `bcrypt.CompareHashAndPassword` kompatibel.
- **Login**: memakai `username` (unik), **bukan** `email`. Kredensial = `username` + `password`.
- **Email opsional**: kolom `users.email` boleh `NULL` (banyak user hasil impor tidak memiliki email).
- **Impor user lama**: `php artisan users:import-legacy` membaca tabel `tuser` dari koneksi `LEGACY_DB_*`
  dan menulis ke `users` (mencocokkan `employee_id` = `NIP`). Password hasil impor = bcrypt default `12345`.
- **Status**: selalu string UPPERCASE agar konsisten dengan enum PHP.
- **Tanggal**: `start_date`/`end_date` bertipe `DATE` (tanpa time). Format API: `YYYY-MM-DD`.
- **JSON column**: `approver_ids` → gunakan `datatypes.JSON` (GORM) atau `[]byte`.
- **Soft delete**: skema Laravel **tidak** memakai `deleted_at` → jangan aktifkan `gorm.DeletedAt`.
- **Timestamps**: kolom tetap `created_at`/`updated_at` (bukan `CreatedAt`), set via tag `column:`.
- **Kolom baru `users` (data karyawan)**: tanggal pakai tipe `DATE` → `*time.Time` + `type:date`;
  nominal (`base_salary`, `fixed_allowance`, `deduction`) tipe `DECIMAL(15,2)`; `kpi_score` `DECIMAL(5,2)`.
- **Kolom baru `leave_types`**: `category` menyimpan slug enum PHP
  (`primary_health`, `family_special`, `civic_worship`); `consumes_annual_quota` boolean (default `true`).
  Enum kategori (label Indonesia) mengikuti `App\Enums\LeaveTypeCategory`.
- **Arsip dokumen karyawan**: path file (string) pada `document_*_url`/`photo_url` di disk `public`.
  Unggahan memakai `multipart/form-data`; API mengembalikan URL absolut.

---


## 2.4 Impor Data User dari Sistem Absensi Lama

Sumber: database `db_absensi_mba` (koneksi `legacy`, read-only) — tabel `tuser`.

| Kolom sumber (`tuser`) | Kolom target (`users`) | Catatan |
|---|---|---|
| `user` | `username` | Bila kosong → dipakai `NIP`. Wajib unik. |
| `NIP` | `employee_id` | Kunci pencocokan (idempotent). |
| `fullname` | `name` | Fallback `NIP`. |
| `email` | `email` | `NULL` bila kosong / bentrok. |
| `type` (1/3) | `employee_type` | 1:employee, 3:manpower. |
| `status` | `is_active` | `Active` → aktif. |
| `group` (1/2/3/4/10) | `legacy_group` | 10 (client) di-skip. |
| `kode_unor` | `kode_unor` | — |
| `id_project` / `id_client` / `id_lokasi` | idem | — |
| `is_coordinator` | `is_coordinator` | — |
| `is_mba` / `is_kam` | *(tidak disimpan)* | Hanya dipakai menentukan role. |
| — | `password` | bcrypt default `12345`. |

Pemetaan peran (`config/legacy_import.php`): `group 2`/koordinator → `manager`; `group 3`/`is_kam` → `general-manager`;
`is_mba` → `admin`; `group 1`/`4` → `staff`; `group 10` → dilewati.

```bash
# Simulasi tanpa menyimpan
php artisan users:import-legacy --dry-run
# Impor riil (password user baru default 12345; tambah --with-balances untuk kuota cuti)
php artisan users:import-legacy --with-balances
```

---

## 3. Standar Response & Error (Ramah Retrofit/Ktor)

### 3.1 Envelope Sukses

```json
{
  "status": "success",
  "message": "OK",
  "data": { }
}
```

### 3.2 Envelope List + Pagination

```json
{
  "status": "success",
  "message": "OK",
  "data": [ ],
  "meta": {
    "page": 1,
    "per_page": 10,
    "total": 132,
    "last_page": 14
  }
}
```

### 3.3 Envelope Error Validasi (HTTP 422)

```json
{
  "status": "error",
  "message": "Data yang diberikan tidak valid.",
  "errors": {
    "email": ["Alamat email wajib diisi."],
    "end_date": ["Sisa kuota cuti Anda 3 hari, sedangkan pengajuan 5 hari."]
  }
}
```

### 3.4 Envelope Error Umum

```json
{
  "status": "error",
  "message": "Anda tidak berwenang memutuskan pengajuan ini.",
  "errors": null,
  "error_code": "UNAUTHORIZED_LEAVE_APPROVAL"
}
```

### 3.5 Tabel Kode Error Domain (meniru `App\Exceptions\Leave\*`)

| error_code | HTTP | Sumber (Laravel) |
|---|---|---|
| `VALIDATION_ERROR` | 422 | FormRequest |
| `INSUFFICIENT_LEAVE_BALANCE` | 422 | `InsufficientLeaveBalanceException` |
| `LEAVE_PERIOD_INVALID` | 422 | `LeavePeriodException` |
| `LEAVE_ALREADY_DECIDED` | 409 | `LeaveAlreadyDecidedException` |
| `UNAUTHORIZED_LEAVE_APPROVAL` | 403 | `UnauthorizedLeaveApprovalException` |
| `APPROVAL_CHAIN_UNAVAILABLE` | 422 | `ApprovalChainUnavailableException` |
| `UNAUTHENTICATED` | 401 | token invalid/kadaluarsa |
| `FORBIDDEN` | 403 | middleware RBAC |
| `NOT_FOUND` | 404 | resource tidak ditemukan |

Konvensi: handler **selalu** mengembalikan `response.Error(...)`/`response.Success(...)`,
tidak pernah raw JSON, agar konsumen Android memakai satu model data class.

---

## 4. Auth & Security Flow

### 4.1 Model Token

| Token | Umur | Isi (claims) | Disimpan |
|---|---|---|---|
| **Access Token** | 15–60 menit | `sub`(user_id), `roles`, `exp`, `iat`, `typ=access` | memori Android |
| **Refresh Token** | 14–30 hari | `sub`, `jti`, `exp`, `typ=refresh` | EncryptedSharedPreferences / Keystore |

- Algoritma: HMAC-SHA256 (`HS256`) dengan `JWT_SECRET`.
- Refresh token dirotasi tiap `refresh`; `jti` refresh yang sudah dipakai dimasukkan daftar revoke
  (tabel `refresh_tokens` **baru milik Go**, atau cache Redis) — tidak menyentuh tabel Laravel.

### 4.2 Alur

1. **Login** `POST /api/v1/auth/login` → cek kredensial `username` + `password` (`bcrypt.Compare`), cek `is_active`,
   rate-limit 5/menit (mirip `LoginRequest.php`), update `last_login_at`, terbitkan access+refresh.
2. **Refresh** `POST /api/v1/auth/refresh` → verifikasi refresh token, rotasi, terbit token baru.
3. **Autorisasi** → middleware `Auth` memverifikasi Bearer token → set `user_id` + `roles` ke context.
4. **Logout** `POST /api/v1/auth/logout` → revoke refresh token aktif.

> **Captcha:** halaman web memakai `mews/captcha` (gambar). Android tidak dapat mengisinya.
> Keputusan: **endpoint login API tanpa captcha**, dikompensasi rate-limit + opsi `device_name`
> untuk audit. (Bila wajib captcha, sediakan `GET /api/v1/auth/captcha` → gambar + key.)

### 4.3 Middleware RBAC

Mapping **gate** Laravel → middleware Go:

| Gate (Laravel) | Aturan | Role diizinkan | Middleware |
|---|---|---|---|
| `manage-users` | `canManageUsers()` | `super-admin`, `admin` | `RequireRole("super-admin","admin")` |
| `manage-organization` | `canManageOrganization()` | `super-admin`, `admin` | `RequireRole("super-admin","admin")` |
| `view-leave-approvals` | `canViewLeaveApprovals()` | semua approver + admin | `RequireRole(...)` |
| `view-all-leaves` | `canViewAllLeaves()` | `super-admin`, `admin` | `RequireRole("super-admin","admin")` |

Approver cuti (`leaveApproverValues()`): `manager`, `general-manager`, `general-manager-hc`, `direktur`.

Aturan khusus (samakan dengan web):
- User **tidak boleh** mengubah peran akunnya sendiri / menonaktifkan diri sendiri.
- **Super Admin terakhir** tidak dapat dihapus.
- Keputusan cuti hanya oleh `current_approver_id` (policy `LeaveRequestPolicy::decide`).

---


## 5. Daftar Lengkap Endpoint `/api/v1`

Legenda Auth: `Public` (tanpa token) · `Bearer` (butuh login) · `Role: x,y` (RBAC).

### 5.1 Auth

| Method | Path | Auth | Request | Response |
|---|---|---|---|---|
| POST | `/api/v1/auth/login` | Public (throttle 5/menit) | `{username, password, device_name?}` | `{access_token, refresh_token, token_type, expires_in, user}` |
| POST | `/api/v1/auth/refresh` | Public (refresh token) | `{refresh_token}` | `{access_token, refresh_token, expires_in}` |
| POST | `/api/v1/auth/logout` | Bearer | `{refresh_token?}` | `{message}` |
| GET | `/api/v1/auth/me` | Bearer | — | `{user:{id,name,username,email,position,phone,is_active,roles[],division,sub_division,permissions[]}}` |
| PUT | `/api/v1/auth/password` | Bearer | `{current_password, password, password_confirmation}` | `{message}` |
| POST | `/api/v1/auth/forgot-password` | Public | `{email}` | `{message}` |
| POST | `/api/v1/auth/reset-password` | Public | `{email, token, password, password_confirmation}` | `{message}` |

### 5.2 Profile

| Method | Path | Auth | Request | Response |
|---|---|---|---|---|
| GET | `/api/v1/profile` | Bearer | — | `{data: user}` |
| PUT | `/api/v1/profile` | Bearer | `{name, email, phone?}` | `{message, data: user}` |
| DELETE | `/api/v1/profile` | Bearer | `{password}` | `{message}` |

### 5.3 Dashboard

| Method | Path | Auth | Request | Response |
|---|---|---|---|---|
| GET | `/api/v1/dashboard` | Bearer | — | `{stats:{total_users,active_users,inactive_users,total_divisions,total_sub_divisions,total_staff,total_roles}, leave_stats:{balance{...}, my_pending, awaiting_my_approval}, recent_leaves[]}` |

### 5.4 Users — Role: `super-admin, admin`

| Method | Path | Auth | Request | Response |
|---|---|---|---|---|
| GET | `/api/v1/users` | Bearer | Query: `search, role, division, sub_division, status(active\|inactive), page, per_page` | list `user` + `meta` |
| POST | `/api/v1/users` | Bearer | `{name, username, email?, password, password_confirmation, role, division_id, sub_division_id?, position?, phone?, is_active}` | `201 {data:user}` |
| GET | `/api/v1/users/{id}` | Bearer | — | `{data:user}` |
| PUT | `/api/v1/users/{id}` | Bearer | seperti POST (password opsional) | `{data:user}` |
| DELETE | `/api/v1/users/{id}` | Bearer | — | `{message}` |
| GET | `/api/v1/users/options` | Bearer | — | `{roles[], divisions[], sub_divisions[]}` (pendukung form) |

> Validasi meniru `UserRequest.php`: Sub Divisi wajib untuk `manager`/`staff`,
> 1 GM per divisi, 1 Manager per sub divisi.

**Field data karyawan (HR) tambahan pada POST/PUT `/api/v1/users` & `{data:user}`**
(semuanya opsional kecuali ditandai):

| Grup | Field |
|---|---|
| Akun & absensi | `username` (unik, dipakai login), `email` (opsional), `employee_type` (1:employee/3:manpower), `kode_unor`, `id_project`, `id_client`, `id_lokasi`, `legacy_group` (1/2/3/4/10), `is_coordinator` |
| Identitas & pribadi | `employee_id` (unik), `place_of_birth`, `date_of_birth`, `gender` (`male\|female`), `marital_status` (`single\|married\|divorced\|widowed`), `address_ktp`, `address_domicile`, `emergency_contact_name`, `emergency_contact_phone`, `emergency_contact_relation` |
| Kepegawaian | `work_location`, `supervisor_id`, `join_date`, `employment_status` (`permanent\|contract\|probation\|intern`), `contract_end_date` |
| Kompensasi & payroll | `base_salary`, `fixed_allowance`, `deduction`, `bank_name`, `bank_account_number`, `bank_account_name`, `npwp`, `bpjs_kesehatan_number`, `bpjs_ketenagakerjaan_number` |
| Waktu kerja | `work_schedule`, `weekly_work_days` |
| Karier & kinerja | `education_level` (`sd\|smp\|sma\|smk\|d3\|s1\|s2\|s3`), `education_major`, `education_institution`, `graduation_year`, `certifications`, `career_history`, `discipline_notes`, `kpi_score` |
| Arsip digital | `photo_url`, `document_ktp_url`, `document_kk_url`, `document_ijazah_url`, `document_contract_url` (URL absolut) |

**Unggah arsip digital & opsi form:**

| Method | Path | Auth | Request | Response |
|---|---|---|---|---|
| POST | `/api/v1/users/{id}/documents` | Bearer Role: `super-admin, admin` | `multipart/form-data`: `photo?`, `document_ktp?`, `document_kk?`, `document_ijazah?`, `document_contract?` | `{message, data:{...urls}}` |
| GET | `/api/v1/users/form-options` | Bearer Role: `super-admin, admin` | — | `{genders[], marital_statuses[], employment_statuses[], education_levels[], roles[], divisions[], sub_divisions[], supervisors[]}` |

> Batas unggah mengikuti `config('hris.documents')`: ukuran maksimum `HRIS_DOCUMENT_MAX_KB`
> dan MIME `HRIS_DOCUMENT_ALLOWED_MIMES` (default `pdf,jpg,jpeg,png`).

### 5.5 Divisions — Role: `super-admin, admin`

| Method | Path | Auth | Request | Response |
|---|---|---|---|---|
| GET | `/api/v1/divisions` | Bearer | Query: `search, status` | `{data:[]}` |
| POST | `/api/v1/divisions` | Bearer | `{name, code, description?, is_active}` | `201 {data}` |
| GET | `/api/v1/divisions/{id}` | Bearer | — | `{data}` |
| PUT | `/api/v1/divisions/{id}` | Bearer | `{name, code, description?, is_active}` | `{data}` |
| PATCH | `/api/v1/divisions/{id}/status` | Bearer | `{is_active}` (opsional; toggle bila kosong) | `{message}` |
| DELETE | `/api/v1/divisions/{id}` | Bearer | Query: `cascade=true` (bila punya sub divisi) | `{message}` |

> `code`: uppercase, regex `^[A-Z0-9_-]+$`, unik. Nonaktif → semua sub divisi ikut nonaktif.
> Hapus ditolak bila masih ada user (di divisi/sub divisinya).

### 5.6 Sub-Divisions — Role: `super-admin, admin`

| Method | Path | Auth | Request | Response |
|---|---|---|---|---|
| GET | `/api/v1/sub-divisions` | Bearer | Query: `search, division, status` | `{data:[]}` |
| POST | `/api/v1/sub-divisions` | Bearer | `{division_id, name, code, description?, is_active}` | `201 {data}` |
| GET | `/api/v1/sub-divisions/{id}` | Bearer | — | `{data}` |
| PUT | `/api/v1/sub-divisions/{id}` | Bearer | `{division_id, name, code, description?, is_active}` | `{data}` |
| PATCH | `/api/v1/sub-divisions/{id}/status` | Bearer | `{is_active}` | `{message}` |
| DELETE | `/api/v1/sub-divisions/{id}` | Bearer | — | `{message}` (ditolak bila masih ada user) |

### 5.7 Organization (read-only) — Bearer

| Method | Path | Auth | Request | Response |
|---|---|---|---|---|
| GET | `/api/v1/organization` | Bearer | — | `{data:{divisions:[{id,name,code,general_manager,sub_divisions:[{id,name,code,manager,staff[]}]}], stats:{divisions,sub_divisions,divisions_with_gm,managers,staff}}}` |

### 5.8 Leaves — Bearer (subset approver/admin)

| Method | Path | Auth | Request | Response |
|---|---|---|---|---|
| GET | `/api/v1/leaves/types` | Bearer | — | `{data:[{id,name,code,category,category_label,description,max_days_per_request,requires_attachment,consumes_annual_quota}]}` |
| GET | `/api/v1/leaves/balance` | Bearer | Query: `year?` | `{data:{year,total_quota,used_quota,remaining_quota,usage_percentage}}` |
| GET | `/api/v1/leaves/colleagues` | Bearer | — | `{data:[{id,name,position}]}` (opsi pengganti tugas) |
| GET | `/api/v1/leaves` | Bearer | Query: `status, year, page, per_page` | list cuti **milik sendiri** + `meta` |
| POST | `/api/v1/leaves` | Bearer | `multipart/form-data`: `leave_type_id, start_date, end_date, reason, delegate_to_user_id?, attachment?` | `201 {message, data}` |
| GET | `/api/v1/leaves/{id}` | Bearer | — | `{data:{..., review_context:{requester_balance, team_conflicts[]}}}` |
| GET | `/api/v1/leaves/approvals` | Bearer (approver) | Query: `status, search, page, per_page` | list pengajuan menunggu keputusan saya + `meta` |
| PATCH | `/api/v1/leaves/{id}/decide` | Bearer (approver) | `{status:"APPROVED"\|"REJECTED", notes?}` (notes wajib ≥5 char bila REJECTED) | `{message, data}` |
| GET | `/api/v1/leaves/all` | Bearer Role: `super-admin, admin` | Query: `search, status, division, leave_type, year, from, to, page, per_page` | rekap semua karyawan + `meta` |

> Urutan registrasi route Gin: daftarkan path statis (`types`, `balance`, `colleagues`,
> `approvals`, `all`) **sebelum** `/:id` agar tidak bentrok.

### 5.9 Master Jenis Cuti (`leave_types`) — Role: `super-admin, admin`

| Method | Path | Auth | Request | Response |
|---|---|---|---|---|
| GET | `/api/v1/leave-types` | Bearer | Query: `search, category, status(active\|inactive)` | `{data:[leave_type]}` |
| POST | `/api/v1/leave-types` | Bearer | `{name, code, category?, description?, max_days_per_request?, requires_attachment, consumes_annual_quota, is_active}` | `201 {data}` |
| GET | `/api/v1/leave-types/{id}` | Bearer | — | `{data}` |
| PUT | `/api/v1/leave-types/{id}` | Bearer | seperti POST | `{data}` |
| PATCH | `/api/v1/leave-types/{id}/status` | Bearer | `{is_active}` (opsional; toggle bila kosong) | `{message}` |
| DELETE | `/api/v1/leave-types/{id}` | Bearer | — | `{message}` (ditolak bila sudah dipakai pengajuan) |

> `code`: uppercase, regex `^[A-Z0-9_]+$`, unik. `category` mengikuti enum PHP `LeaveTypeCategory`.
> Hapus jenis cuti **ditolak** bila sudah dipakai pada `leave_requests` (FK `restrictOnDelete`);
> alternatifnya nonaktifkan (`is_active = false`) agar tidak tampil pada form pengajuan.
> Jenis nonaktif tidak boleh dipakai pada `POST /api/v1/leaves` (validasi `Rule::exists(...)->where('is_active', true)`).

---


## 6. Aturan Bisnis yang Direplikasi dari Laravel

### 6.1 Approval Chain (`LeaveApprovalChain.php`)

| Peran pemohon | Rantai approver (berurutan, dinamis) |
|---|---|
| `staff` | Manager (kepala sub divisi) → General Manager (kepala divisi) → GM HC |
| `manager` | General Manager → GM HC |
| `general-manager` | GM HC → Direktur |
| `general-manager-hc` / lainnya | GM HC → Direktur |

Aturan: approver nonaktif/`null` **dilewati**; pemohon sendiri & duplikat dibuang.
`current_approver_id = approver[0]`, `current_step = 1`, `total_steps = len(approver)`.

### 6.2 Hari Kerja (`WorkingDayCalculator.php`)

- Hitung hari **kerja** inklusif antara `start_date`..`end_date`.
- Sabtu & Minggu dikecualikan (ISO: 6=Sabtu, 7=Minggu).
- Bila total hari kerja < 1 → error `LEAVE_PERIOD_INVALID`.

### 6.3 Pengajuan (`LeaveRequestService::submit`)

1. `end_date >= start_date` (else `LEAVE_PERIOD_INVALID`).
2. Hitung hari kerja ≥ 1.
3. Cek tumpang tindih pengajuan aktif milik user (else `LEAVE_PERIOD_INVALID`).
4. Cek sisa kuota (`leave_balances`) **hanya bila** `leave_types.consumes_annual_quota = true`
   (else `INSUFFICIENT_LEAVE_BALANCE`); jenis cuti di luar kuota tahunan dilewati.
5. Bangun rantai approver (kosong → `APPROVAL_CHAIN_UNAVAILABLE`).
6. Simpan lampiran ke disk `public` (path `leave-attachments/...`).
7. Transaksi: buat `leave_requests` + `approval_histories` (status `SUBMITTED`).
   Gagal transaksi → hapus lampiran (hindari file yatim).

### 6.4 Keputusan (`decide`)

- Transaksi + `SELECT ... FOR UPDATE` pada baris `leave_requests`.
- Sudah bukan `PENDING` → `LEAVE_ALREADY_DECIDED` (409).
- Bukan `current_approver_id` → `UNAUTHORIZED_LEAVE_APPROVAL` (403).
- `REJECTED` → set status REJECTED, `current_approver_id=null`, `decided_at=now`, simpan histori.
- `APPROVED` → jika belum tahap akhir, majukan `current_step`; jika **tahap akhir**:
  - `SELECT ... FOR UPDATE` baris `leave_balances` tahun `start_date`,
  - cek ulang `remaining_quota >= total_days` (else `INSUFFICIENT_LEAVE_BALANCE`),
  - `used_quota += days`, `remaining_quota -= days` (ekspresi SQL atomik),
  - set status APPROVED, `decided_at=now`.

> Pemotongan kuota (dan pengecekan ulang `remaining_quota`) **hanya** dijalankan bila
> `leave_types.consumes_annual_quota = true`. Jenis cuti lain langsung di-`APPROVED`
> tanpa menyentuh tabel `leave_balances`.

### 6.5 Organisasi & User

- 1 divisi = 1 General Manager; 1 sub divisi = 1 Manager (staff bebas).
- Sub divisi yang dipilih wajib berada di bawah divisi user.
- Nonaktifkan divisi → nonaktifkan semua sub divisinya.
- Hapus divisi ditolak bila ada user; butuh `cascade=true` bila masih ada sub divisi.
- Hapus sub divisi ditolak bila ada user.

---

### 6.6 Notifikasi Email Pengajuan Cuti

Setiap pengajuan cuti mengirim **email pemberitahuan ke pihak terkait** (implementasi web: `App\Services\Leave\LeaveNotificationService`):

| Kejadian | Penerima | Isi |
|---|---|---|
| Pengajuan dibuat | Approver tahap 1 **dan** pemohon | "Menunggu persetujuan Anda" (approver) & konfirmasi (pemohon) |
| Disetujui (belum final) | Pemohon **dan** approver berikutnya | Diteruskan ke atasan berikutnya |
| Disetujui (tahap akhir) | Pemohon | Cuti disetujui penuh |
| Ditolak | Pemohon | Cuti ditolak |

- Mailable: `App\Mail\LeaveRequestMail` (view `resources/views/mail/leave-request.blade.php`).
- Pengiriman dibungkus try/catch: kegagalan email **tidak** menggagalkan pengajuan/approval; email hanya dikirim bila user punya alamat email.
- Konfigurasi SMTP lewat `.env`: `MAIL_MAILER`, `MAIL_HOST`, `MAIL_PORT`, `MAIL_USERNAME`, `MAIL_PASSWORD`, `MAIL_ENCRYPTION`, `MAIL_FROM_ADDRESS`, `MAIL_FROM_NAME`.
- Go API (`/api/v1/leaves`) sebaiknya mengirim notifikasi email yang sama agar konsisten.

---

### 6.7 Notifikasi Aplikasi (Push) untuk Hasil Persetujuan Cuti

Backend mengirim **notifikasi ke aplikasi** (mobile) ketika siklus persetujuan cuti berakhir:

| Event | Kapan | Penerima |
|---|---|---|
| `leave.approved` | Rantai approval **komplit** (tahap terakhir menyetujui) | **Pemohon** |
| `leave.rejected` | Pengajuan **ditolak** (tahap mana pun) | **Pemohon** |
| `leave.forwarded` (opsional) | Tiap tahap maju ke atasan berikutnya | Approver berikutnya |
| `leave.submitted` (opsional) | Pengajuan dibuat | Approver tahap 1 |

> Yang **wajib** hanya `leave.approved` dan `leave.rejected`, keduanya ditujukan ke **pemohon**.

**Mekanisme:** backend (Laravel web & Go API) memanggil **Notification Gateway** via HTTP POST
(outbound); gateway meneruskan ke FCM/APNs. Backend tidak mengirim langsung ke perangkat.

**Request (backend → gateway):** `POST {APP_NOTIFICATION_URL}`
Header: `Authorization: Bearer {APP_NOTIFICATION_TOKEN}`, `Idempotency-Key: {event_id}`, `Content-Type: application/json`

```json
{
  "event_id": "leave:9:APPROVED:1700000000",
  "event": "leave.approved",
  "reference": { "type": "leave_request", "id": 9 },
  "recipient": { "user_id": 22, "nip": "1001", "username": "1001", "email": "budi@x.id" },
  "title": "Pengajuan Cuti Disetujui",
  "body": "Pengajuan cuti 12 Jan 2026 – 13 Jan 2026 telah disetujui penuh.",
  "data": {
    "leave_request_id": 9,
    "status": "APPROVED",
    "current_step": 3,
    "total_steps": 3,
    "decided_at": "2026-01-05T10:00:00+07:00",
    "deep_link": "mbahris://leave/9"
  }
}
```

Contoh **ditolak** (`leave.rejected`): `"status":"REJECTED"`, `"title":"Pengajuan Cuti Ditolak"`,
`"body":"Pengajuan cuti 12 Jan 2026 ditolak."`, dan `"data":{"notes":"<alasan penolakan>", ...}`.

**Respons gateway:** `2xx` = diterima; `non-2xx`/timeout → retry dengan backoff.

**Konfigurasi `.env`:**
```
APP_NOTIFICATION_ENABLED=true   # placeholder — set true hanya setelah gateway siap
APP_NOTIFICATION_URL=https://gateway.example/api/notifications   # placeholder
APP_NOTIFICATION_TOKEN=change-me # placeholder
APP_NOTIFICATION_TIMEOUT=5
APP_NOTIFICATION_RETRIES=3
```

**Resolusi penerima/device:**
- Opsi A (disarankan): gateway menyimpan device token & resolve dari `user_id`/`nip`; backend cukup mengirim identitas penerima.
- Opsi B: backend menyimpan device token (tabel `device_tokens`: `user_id`, `platform`, `token`, `last_seen_at`) dan mengirim `tokens[]`.

**Aturan implementasi:**
- Kirim **setelah commit** transaksi approval (saat status menjadi final `APPROVED`/`REJECTED`).
- Dibungkus try/catch — kegagalan notifikasi **tidak** menggagalkan approval.
- Disarankan async (queue/job) + retry/backoff; idempotency via `event_id`/`Idempotency-Key`.
- Jika `APP_NOTIFICATION_ENABLED=false` atau URL kosong → notifikasi dilewati (kill-switch).

> **Status implementasi:** endpoint gateway **belum dibuat** — `APP_NOTIFICATION_URL`/`TOKEN` masih **placeholder**
> (ganti setelah API gateway tersedia, lalu set `APP_NOTIFICATION_ENABLED=true`). Sisi web Laravel sudah
> mengimplementasikan pengiriman **sinkron** tepat setelah status menjadi final:
> `App\Services\Notification\AppNotificationService` (dipanggil dari `LeaveRequestService::decide()`).
> Go API (`/api/v1/leaves/{id}/decide`) mengirim payload **yang sama** setelah approval final/ditolak.

---

## 7. Konfigurasi & Deployment

`.env` (contoh):

```
APP_ENV=production
APP_PORT=8080
DB_DSN=user:pass@tcp(127.0.0.1:3306)/mbahris?parseTime=true
JWT_SECRET=change-me
JWT_ACCESS_TTL=30m
JWT_REFRESH_TTL=336h        # 14 hari
HRIS_LEAVE_DEFAULT_QUOTA=12
HRIS_LEAVE_ATTACHMENT_DISK=public
HRIS_LEAVE_MAX_ATTACHMENT_KB=2048
HRIS_LEAVE_ALLOWED_MIMES=pdf,jpg,jpeg,png
HRIS_DOCUMENT_DISK=public
HRIS_DOCUMENT_MAX_KB=4096
APP_NOTIFICATION_ENABLED=false      # set true setelah gateway siap
APP_NOTIFICATION_URL=https://gateway.example/api/notifications   # placeholder — ganti setelah API dibuat
APP_NOTIFICATION_TOKEN=change-me    # placeholder
APP_NOTIFICATION_TIMEOUT=5
APP_NOTIFICATION_RETRIES=3
CORS_ALLOWED_ORIGINS=*
```

- Lampiran disajikan dari disk `public` (path sama seperti Laravel) → URL absolut pada resource.
- **Tidak menjalankan migrasi destruktif**: Go hanya membaca skema; perubahan skema dilakukan Laravel.
- Deploy: build single binary (`CGO_ENABLED=0 go build`) + reverse proxy (Nginx).

---

## 8. Roadmap Implementasi (bertahap)

| Fase | Deliverable |
|---|---|
| 1 | Bootstrap proyek Go, konfigurasi, koneksi DB, envelope response, error handler |
| 2 | Auth (login/refresh/logout/me + middleware JWT & RBAC) |
| 3 | Dashboard, Profile, Organization (read) |
| 4 | Leaves: types, balance, colleagues, index, store, show |
| 5 | Leaves: approvals, decide, all (admin) |
| 6 | Users CRUD + validasi hierarki |
| 7 | Divisions & Sub-Divisions CRUD |
| 8 | Hardening: rate-limit, logging, Swagger, uji kontrak dengan Android |
| 9 | Master Jenis Cuti CRUD (`/leave-types`) + sinkron `category` & `consumes_annual_quota` |
| 10 | Data karyawan HR lengkap (profil, payroll, dokumen) + unggah arsip digital |
| 11 | Notifikasi aplikasi (push) saat approval cuti komplit (`leave.approved`) & ditolak (`leave.rejected`) — §6.7 |

---

## 9. Pemetaan Modul Web → Endpoint API (Checklist Cakupan)

| Modul Web (Laravel) | Sudah ada API? | Endpoint Go |
|---|---|---|
| Login/Logout/Password | Tidak | §5.1 |
| Profile | Tidak | §5.2 |
| Dashboard | Tidak | §5.3 |
| Users (CRUD) | Tidak | §5.4 |
| Divisions (CRUD) | Tidak | §5.5 |
| Sub-Divisions (CRUD) | Tidak | §5.6 |
| Organization (read) | Tidak | §5.7 |
| Leaves (khusus `Api\LeaveRequestController`) | **Ya (sebagian)** | §5.8 |
| Master Jenis Cuti (`leave_types`) CRUD | Tidak | §5.9 |
| Rekap semua cuti | Tidak | `/leaves/all` |

---

*Sisi web Laravel sudah diimplementasikan untuk: master jenis cuti (CRUD), kolom `category` &*
*`consumes_annual_quota` pada `leave_types`, serta data karyawan HR lengkap pada `users`.*
*Sisi API Go pada dokumen ini belum ditulis dan menunggu review sebelum fase 1 dimulai.*

