# Panduan Integrasi Android — MBA HRIS API

Dokumen ini berisi catatan praktis bagi pengembang klien **Android** yang
mengonsumsi REST API `/api/v1` (lihat `swagger.yaml` untuk kontrak lengkap dan
`postman_collection.json` untuk contoh request yang siap dijalankan).

- **Base URL dev:** `http://127.0.0.1:8080/api/v1`
  (dari emulator Android: `http://10.0.2.2:8080/api/v1`)
- **Format:** JSON (`application/json`), kecuali `POST /leaves` yang memakai
  `multipart/form-data`.
- **Auth:** JWT Bearer (`Authorization: Bearer <access_token>`).

---

## 1. Envelope Response (satu model data class)

Semua endpoint memakai envelope seragam, sehingga klien cukup memiliki **satu**
pembungkus generik.

**Sukses**

```json
{ "status": "success", "message": "OK", "data": { }, "meta": { } }
```

**Error**

```json
{
  "status": "error",
  "message": "Data yang diberikan tidak valid.",
  "errors": { "email": ["email wajib diisi."] },
  "error_code": "VALIDATION_ERROR"
}
```

Ketentuan penting:

| Field | Keterangan |
|---|---|
| `status` | Selalu `"success"` atau `"error"` — cek field ini, **jangan** hanya mengandalkan HTTP status |
| `message` | Pesan siap-tampil (Bahasa Indonesia) untuk `Toast`/`Snackbar` |
| `data` | Objek **atau** array (tergantung endpoint) atau `null` |
| `meta` | Hanya pada endpoint list: `page`, `per_page`, `total`, `last_page` |
| `errors` | `null` untuk error umum; berisi map `field -> [pesan]` untuk `422` |
| `error_code` | Kode domain mesin (tabel di §5) — pakai untuk logika program |

> **Tips:** karena `data` bisa berupa array maupun objek, gunakan
> `JsonElement`/`JsonObject` per-endpoint, atau `@JsonClass(generateAdapter = true)`
> dengan tipe spesifik per endpoint (direkomendasikan agar type-safe).

```kotlin
data class ApiEnvelope<T>(
    val status: String,
    val message: String,
    val data: T? = null,
    val meta: Meta? = null,
    val errors: Map<String, List<String>>? = null,
    @SerializedName("error_code") val errorCode: String? = null,
)

data class Meta(
    val page: Int,
    @SerializedName("per_page") val perPage: Int,
    val total: Long,
    @SerializedName("last_page") val lastPage: Int,
)
```

---

## 2. Format Tanggal & Waktu (ISO-8601)

Server memakai **dua** format berbeda. Jangan campur keduanya.

### 2.1 Field bertipe DATE — `yyyy-MM-dd` (tanpa zona waktu)

| Field | Contoh |
|---|---|
| `start_date`, `end_date` (request **dan** response pengajuan cuti) | `2026-12-07` |
| Query param `from`, `to` pada `GET /leaves/all` | `2026-12-01` |

Saat **mengirim** (form multipart / query), kirim apa adanya sebagai string
`yyyy-MM-dd`. Jangan mengirim `toISOString()` milik JavaScript/Kotlin yang
menghasilkan `2026-12-07T00:00:00.000Z` — akan ditolak `422`
(`datetime=2006-01-02`).

```kotlin
// API 26+ (java.time). Untuk minSdk < 26, aktifkan core library desugaring.
val api: DateTimeFormatter = DateTimeFormatter.ofPattern("yyyy-MM-dd")
val kirim: String = LocalDate.now().plusDays(1).format(api)   // "2026-12-01"
val terima: LocalDate = LocalDate.parse(response.startDate, api)
```

### 2.2 Field bertipe TIMESTAMP — ISO-8601 dengan offset

| Field | Contoh |
|---|---|
| `created_at`, `last_login_at` | `2026-11-30T15:10:02+07:00` |
| `submitted_at`, `decided_at`, `action_at` | `2026-11-30T15:19:00+07:00` |
| `time` (health check) | `2026-11-30T13:52:01+07:00` |

```kotlin
// Kembalikan Instant (UTC) agar aman ditampilkan dengan zona waktu perangkat.
fun parseIso(timestamp: String?): Instant? =
    timestamp?.let { OffsetDateTime.parse(it, DateTimeFormatter.ISO_OFFSET_DATE_TIME).toInstant() }

// Tampilkan ke pengguna (contoh WIB):
val tampil = parseIso(data.submittedAt)?.atZone(ZoneId.of("Asia/Jakarta"))
    ?.format(DateTimeFormatter.ofPattern("dd MMM yyyy HH:mm"))
```

Catatan:

- Offset yang dikirim server bisa `+07:00` (Asia/Jakarta). **Jangan** memakai
  `SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ss")` tanpa `X`/`XXX` — parsing gagal.
- Semua timestamp dapat bernilai `null` (mis. `decided_at` saat masih PENDING).
- Field `period_label` (mis. `7 Des 2026 – 9 Des 2026`) **sudah diformat server**
  dalam Bahasa Indonesia; pakai langsung untuk kebutuhan tampilan dan **jangan**
  di-parse.
- Perbandingan tanggal untuk validasi form dilakukan pada tanggal **hari kerja**
  (Sabtu & Minggu tidak dihitung server) — jangan menghitung sendiri `total_days`
  di klien, cukup tampilkan nilai dari respons.

---

## 3. Penyimpanan Token

- **Access token** → simpan **hanya di memori** (mis. properti `SessionManager`
  singleton). Umur default **30 menit** (`expires_in: 1800`).
- **Refresh token** → simpan pada `EncryptedSharedPreferences`
  (AndroidX Security Crypto) sehingga sesi tetap aktif setelah app dibuka ulang.
  Umur default **14 hari**; **dirotasi** setiap refresh.
- Setiap login/refresh **wajib** menimpa kedua token dengan nilai terbaru
  (refresh token lama langsung dicabut server — `401` bila dipakai ulang).

```kotlin
object TokenStore {
    @Volatile var accessToken: String? = null          // memori saja

    fun saveRefresh(context: Context, token: String) {
        encryptedPrefs(context).edit().putString("refresh_token", token).apply()
    }
    fun refreshToken(context: Context): String? =
        encryptedPrefs(context).getString("refresh_token", null)

    fun clear(context: Context) {
        accessToken = null
        encryptedPrefs(context).edit().remove("refresh_token").apply()
    }
}
```

> `POST /auth/logout` hanya mencabut **refresh token**. Access token yang sudah
> diterbitkan tetap valid sampai kadaluarsa (stateless) — karena itu klien
> **wajib** menghapus token lokal setelah logout agar tidak dipakai lagi.

---

## 4. Auto-Refresh Token dengan OkHttp

Pola yang dipakai: **`Interceptor`** untuk menempelkan header Bearer, dan
**`Authenticator`** untuk menangani `401` (refresh lalu ulangi request).

### 4.1 Interface Retrofit

```kotlin
interface AuthApi {
    @POST("auth/login")
    suspend fun login(@Body body: LoginRequest): ApiEnvelope<LoginData>

    // Endpoint refresh dipisah agar dapat dipanggil dari Authenticator (tanpa auth).
    @POST("auth/refresh")
    suspend fun refresh(@Body body: RefreshRequest): ApiEnvelope<TokenData>

    @POST("auth/logout")
    suspend fun logout(@Body body: LogoutRequest = LogoutRequest(null)): ApiEnvelope<Any?>

    @GET("auth/me")
    suspend fun me(): ApiEnvelope<MeData>
}

data class LoginRequest(val username: String, val password: String,
                        @SerializedName("device_name") val deviceName: String? = null)
data class RefreshRequest(@SerializedName("refresh_token") val refreshToken: String)
data class LogoutRequest(@SerializedName("refresh_token") val refreshToken: String?)
data class LoginData(
    @SerializedName("access_token") val accessToken: String,
    @SerializedName("refresh_token") val refreshToken: String,
    @SerializedName("token_type") val tokenType: String,
    @SerializedName("expires_in") val expiresIn: Long,
    val user: AuthUser,
)
data class TokenData(
    @SerializedName("access_token") val accessToken: String,
    @SerializedName("refresh_token") val refreshToken: String,
    @SerializedName("token_type") val tokenType: String,
    @SerializedName("expires_in") val expiresIn: Long,
)
```

### 4.2 Interceptor: menempelkan Bearer + melewati endpoint publik

```kotlin
/** Endpoint yang tidak boleh memakai Bearer (login/refresh/forgot/reset/health). */
private val PUBLIC_PATHS = setOf(
    "auth/login", "auth/refresh", "auth/forgot-password", "auth/reset-password", "health",
)

class AuthInterceptor(private val context: Context) : Interceptor {
    override fun intercept(chain: Interceptor.Chain): Response {
        val request = chain.request()
        val relative = request.url.encodedPath.substringAfter("/api/v1/").trimStart('/')

        if (relative in PUBLIC_PATHS) return chain.proceed(request)

        val token = TokenStore.accessToken
            ?: return chain.proceed(request)   // Authenticator akan menangani 401

        return chain.proceed(
            request.newBuilder()
                .header("Authorization", "Bearer $token")
                .header("Accept", "application/json")
                .build()
        )
    }
}
```

### 4.3 Konfigurasi OkHttp/Retrofit

```kotlin
val json = Json { ignoreUnknownKeys = true; explicitNulls = false }

// Klien khusus untuk refresh: TANPA Authenticator (mencegah rekursi).
private val refreshClient = OkHttpClient.Builder()
    .connectTimeout(15, TimeUnit.SECONDS)
    .readTimeout(30, TimeUnit.SECONDS)
    .build()

private val refreshApi: AuthApi = Retrofit.Builder()
    .baseUrl(BASE_URL)
    .client(refreshClient)
    .addConverterFactory(json.asConverterFactory("application/json".toMediaType()))
    .build()
    .create(AuthApi::class.java)

fun buildApi(context: Context, onSessionExpired: () -> Unit): ApiClient {
    val client = OkHttpClient.Builder()
        .connectTimeout(15, TimeUnit.SECONDS)
        .readTimeout(30, TimeUnit.SECONDS)
        .writeTimeout(60, TimeUnit.SECONDS)          // untuk upload multipart
        .addInterceptor(AuthInterceptor(context))
        .authenticator(TokenAuthenticator(context, refreshApi, onSessionExpired))
        .addInterceptor(HttpLoggingInterceptor().apply {
            level = if (BuildConfig.DEBUG) HttpLoggingInterceptor.Level.BODY
                    else HttpLoggingInterceptor.Level.NONE
        })
        .build()

    val retrofit = Retrofit.Builder()
        .baseUrl(BASE_URL)   // WAJIB berakhir dengan "/", mis. "http://10.0.2.2:8080/api/v1/"
        .client(client)
        .addConverterFactory(json.asConverterFactory("application/json".toMediaType()))
        .build()

    return ApiClient(retrofit)
}
```

> `BASE_URL` **harus** diakhiri `/` (Retrofit mensyaratkan itu), contoh
> `http://10.0.2.2:8080/api/v1/`. Path Retrofit ditulis tanpa `/` di depan
> (mis. `@POST("auth/login")`).

### 4.4 Authenticator: refresh sekali saja (single-flight)

`Authenticator` dipanggil OkHttp **hanya** ketika server membalas `401`.
Karena refresh token **dirotasi**, refresh harus dijalankan **satu kali** saja
meskipun banyak request gagal bersamaan.

```kotlin
class TokenAuthenticator(
    private val context: Context,
    private val refreshApi: AuthApi,           // Retrofit TANPA Authenticator
    private val onSessionExpired: () -> Unit,
) : Authenticator {

    private val lock = Any()

    override fun authenticate(route: Route?, response: Response): Request? {
        val path = response.request.url.encodedPath

        // 1) Jangan pernah menangani endpoint publik (mencegah loop tak berujung).
        if (path.endsWith("/auth/login") || path.endsWith("/auth/refresh")) return null

        // 2) Sudah pernah diulang sekali -> menyerah (hindari retry tanpa batas).
        if (response.priorResponse != null) {
            onSessionExpired()
            return null
        }

        val failedToken = response.request.header("Authorization")
            ?.removePrefix("Bearer ")?.trim()

        synchronized(lock) {
            // 3) Request lain sudah memperbarui token -> cukup ulangi dengan token itu.
            val current = TokenStore.accessToken
            if (current != null && current != failedToken) {
                return response.request.newBuilder()
                    .header("Authorization", "Bearer $current")
                    .build()
            }

            val refreshToken = TokenStore.refreshToken(context)
            if (refreshToken.isNullOrBlank()) {
                onSessionExpired()
                return null
            }

            // 4) Panggil POST /auth/refresh secara sinkron (Authenticator tidak suspend).
            val result = runCatching {
                refreshApi.refresh(RefreshRequest(refreshToken)).execute()
            }.getOrNull()

            val data = result?.takeIf { it.isSuccessful }?.body()?.data
            if (data == null) {
                // Refresh token ditolak / kadaluarsa -> sesi berakhir.
                TokenStore.clear(context)
                onSessionExpired()
                return null
            }

            // 5) ROTASI: simpan SELALU kedua token terbaru.
            TokenStore.accessToken = data.accessToken
            TokenStore.saveRefresh(context, data.refreshToken)

            return response.request.newBuilder()
                .header("Authorization", "Bearer ${data.accessToken}")
                .build()
        }
    }
}
```

| Aspek | Perilaku yang diharapkan |
|---|---|
| Kapan aktif | Hanya pada HTTP `401` (token tidak ada/kadaluarsa/invalid) |
| Single-flight | `synchronized(lock)` + cek "token sudah berubah" → N request paralel = 1× refresh |
| Rotasi | Refresh token lama **langsung dicabut** server → wajib simpan token baru |
| Batas percobaan | `priorResponse != null` → berhenti, paksa logout |
| Endpoint publik | `auth/login` & `auth/refresh` tidak ditangani Authenticator |
| Refresh gagal | Hapus sesi lokal + `onSessionExpired()` (navigasi ke halaman Login) |

Catatan tambahan:

- **Retry aman** untuk `GET` maupun `POST`: `401` berarti server belum memproses
  request (termasuk `POST /leaves` multipart).
- **Jangan** retry untuk `403` (role tidak memenuhi / akun nonaktif) dan `422`
  (validasi) — keduanya bukan masalah token.
- Opsional refresh **proaktif**: simpan `expires_in` saat login/refresh, lalu
  refresh di latar belakang bila sisa umur < 60 detik (mengurangi satu request
  yang gagal 401).
- `POST /auth/logout` bersifat idempoten: tetap kirim `refresh_token` agar token
  dicabut server, tetapi kegagalannya tidak perlu memblokir logout lokal.

### 4.5 Menangani sesi berakhir

```kotlin
object SessionEvents {
    private val _expired = MutableSharedFlow<Unit>(extraBufferCapacity = 1)
    val expired: SharedFlow<Unit> = _expired

    fun notifyExpired() {
        TokenStore.accessToken = null
        _expired.tryEmit(Unit)
    }
}

// Di Activity/Fragment:
lifecycleScope.launch {
    SessionEvents.expired.collect { navigateToLogin(clearBackStack = true) }
}
```

---

## 5. Upload Multipart — `POST /api/v1/leaves`

Pengajuan cuti adalah **satu-satunya** endpoint yang menerima
`multipart/form-data`.

| Bagian | Tipe | Wajib | Aturan |
|---|---|---|---|
| `leave_type_id` | text | ya | ID jenis cuti **aktif** (`GET /leaves/types`) |
| `start_date` | text | ya | `yyyy-MM-dd`, tidak boleh sebelum **hari ini** |
| `end_date` | text | ya | `yyyy-MM-dd`, harus ≥ `start_date` |
| `reason` | text | ya | 5–1000 karakter |
| `delegate_to_user_id` | text | tidak | ID rekan dari `GET /leaves/colleagues`; **hilangkan** bila tidak dipilih |
| `attachment` | file | kondisional | Wajib bila `requires_attachment = true`. Tipe `pdf/jpg/jpeg/png`, maks **2048 KB** |

### 5.1 Interface Retrofit

```kotlin
interface LeaveApi {
    @Multipart
    @POST("leaves")                 // JANGAN tambahkan header Content-Type manual!
    suspend fun submitLeave(
        @Part("leave_type_id") leaveTypeId: RequestBody,
        @Part("start_date") startDate: RequestBody,
        @Part("end_date") endDate: RequestBody,
        @Part("reason") reason: RequestBody,
        @Part("delegate_to_user_id") delegateToUserId: RequestBody?,   // null = tidak dikirim
        @Part attachment: MultipartBody.Part?,                          // null = tanpa lampiran
    ): ApiEnvelope<LeaveRequest>
}
```

> **Kesalahan paling umum:** menambahkan `.addHeader("Content-Type", "multipart/form-data")`.
> Header tersebut harus ditulis otomatis oleh OkHttp lengkap dengan `boundary`.
> Menyetelnya manual membuat server gagal membaca form (`422 body`).

### 5.2 Membangun request

```kotlin
private fun String.asTextPart(): RequestBody =
    toRequestBody("text/plain; charset=utf-8".toMediaType())

suspend fun submitLeave(context: Context, form: LeaveForm, attachmentUri: Uri?) {
    val part = attachmentUri?.let { it.toMultipartPart(context, name = "attachment") }

    val response = ApiClient.leaveApi.submitLeave(
        leaveTypeId = form.leaveTypeId.toString().asTextPart(),
        startDate = form.startDate,            // sudah "yyyy-MM-dd"
        endDate = form.endDate,
        reason = form.reason,
        delegateToUserId = form.delegateToUserId
            ?.takeIf { it > 0 }
            ?.toString()?.asTextPart(),        // null bila tidak dipilih
        attachment = part,
    )

    if (response.status != "success") { /* tangani error_code (lihat §6) */ }
}

private fun Uri.toMultipartPart(context: Context, name: String): MultipartBody.Part {
    val resolver = context.contentResolver
    val mime = resolver.getType(this) ?: "application/octet-stream"
    val fileName = displayName(resolver) ?: "lampiran.pdf"
    val bytes = resolver.openInputStream(this)!!.use { it.readBytes() }

    // Validasi sisi klien (server TETAP memvalidasi -> 422 attachment).
    require(bytes.size <= MAX_ATTACHMENT_BYTES) { "Ukuran lampiran maksimal 2 MB." }
    require(fileName.substringAfterLast('.', "").lowercase() in ALLOWED_EXTENSIONS) {
        "Lampiran harus berupa PDF, JPG, atau PNG."
    }

    // PENTING: sertakan nama file + ekstensi — server memvalidasi berdasarkan EKSTENSI.
    return MultipartBody.Part.createFormData(
        name,
        fileName,
        bytes.toRequestBody(mime.toMediaTypeOrNull()),
    )
}

private const val MAX_ATTACHMENT_BYTES = 2048L * 1024L
private val ALLOWED_EXTENSIONS = setOf("pdf", "jpg", "jpeg", "png")

private fun Uri.displayName(resolver: ContentResolver): String? =
    resolver.query(this, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { cursor ->
        if (cursor.moveToFirst()) cursor.getString(0) else null
    }
```

### 5.3 Memilih berkas (Storage Access Framework)

```kotlin
val pickFile = registerForActivityResult(ActivityResultContracts.GetContent()) { uri ->
    uri?.let(viewModel::setAttachment)      // simpan Uri, baca stream saat submit
}
pickFile.launch("*/*")                       // filter & validasi di sisi aplikasi
```

### 5.4 (Opsional) Indikator progres upload

```kotlin
class ProgressRequestBody(
    private val bytes: ByteArray,
    private val contentType: MediaType?,
    private val onProgress: (sent: Long, total: Long) -> Unit,
) : RequestBody() {
    override fun contentType() = contentType
    override fun contentLength() = bytes.size.toLong()

    override fun writeTo(sink: BufferedSink) {
        val chunkSize = 8 * 1024
        var offset = 0
        while (offset < bytes.size) {
            val size = minOf(chunkSize, bytes.size - offset)
            sink.write(bytes, offset, size)
            offset += size
            onProgress(offset.toLong(), bytes.size.toLong())
        }
    }
}
```

### 5.5 Jebakan umum multipart

| Masalah | Penyebab / Solusi |
|---|---|
| `422` dengan `errors.body` = "Format JSON tidak valid." | Header `Content-Type` multipart disetel manual / body tidak terbaca. Hapus header manual. |
| `422` `attachment: ["... wajib melampirkan ..."]` | Lampiran tidak terkirim atau nama bagian bukan `attachment`. |
| `422` `attachment: ["lampiran harus berupa file bertipe: ..."]` | Nama file **tanpa ekstensi** (mis. hasil kamera tanpa `.jpg`). Beri nama ber-ekstensi. |
| `422` `attachment: ["lampiran maksimal 2048 KB."]` | Ukuran melebihi batas; kompres/perkecil dahulu. |
| `422` `start_date: ["tanggal mulai tidak boleh sebelum hari ini."]` | Tanggal dihitung server memakai zona `Asia/Jakarta`. |
| Upload timeout pada koneksi lambat | Naikkan `writeTimeout` (contoh 60 detik) pada `OkHttpClient`. |

---

## 6. Daftar Kode HTTP & `error_code`

Gunakan **`error_code`** (bukan `message`) untuk menentukan logika program;
`message` hanya untuk ditampilkan ke pengguna.

| HTTP | `error_code` | Arti | Tindakan di klien |
|---|---|---|---|
| 200 | — | Sukses | Lanjutkan |
| 201 | — | Resource dibuat (`POST /leaves`) | Tampilkan pesan sukses |
| 401 | `UNAUTHENTICATED` | Token tidak ada/kadaluarsa/invalid, **atau** kredensial login salah | Trigger refresh token; bila refresh gagal → logout & buka Login |
| 403 | `FORBIDDEN` | Role tidak memenuhi (RBAC) atau tidak berwenang atas resource | Sembunyikan aksi/menu; tampilkan `message` |
| 403 | `ACCOUNT_INACTIVE` | Akun dinonaktifkan (saat login) | Hapus sesi; arahkan ke Login + hubungi admin |
| 403 | `UNAUTHORIZED_LEAVE_APPROVAL` | Bukan approver pada tahap aktif pengajuan | Muat ulang detail; sembunyikan tombol Setujui/Tolak |
| 404 | `NOT_FOUND` | Resource/endpoint tidak ada (termasuk `id` non-numerik) | Tampilkan kondisi kosong / kembali |
| 405 | `METHOD_NOT_ALLOWED` | Method HTTP salah | Bug klien — perbaiki |
| 409 | `LEAVE_ALREADY_DECIDED` | Pengajuan sudah diputuskan (bukan PENDING lagi) | Muat ulang daftar/detail |
| 422 | `VALIDATION_ERROR` | Validasi field gagal; `errors` berisi pesan **per-field** | Petakan `errors[field]` ke input terkait |
| 422 | `INSUFFICIENT_LEAVE_BALANCE` | Sisa kuota tidak mencukupi | Tampilkan `message`; arahkan ke halaman kuota |
| 422 | `LEAVE_PERIOD_INVALID` | Rentang tanggal tidak valid / tidak memuat hari kerja / tumpang tindih | Tampilkan `message`, minta pengguna memilih tanggal lain |
| 422 | `APPROVAL_CHAIN_UNAVAILABLE` | Belum ada atasan yang dapat menyetujui | Tampilkan `message` (hubungi admin HRIS) |
| 429 | `TOO_MANY_REQUESTS` | Throttle `forgot-password` (60 detik) | Tampilkan hitung mundur sebelum mencoba lagi |
| 500 | `INTERNAL_SERVER_ERROR` | Kesalahan tak terduga di server | Pesan generik + tawarkan coba lagi |
| 503 | `SERVICE_UNAVAILABLE` | Database tidak tersedia (endpoint `health`) | Tampilkan layar gangguan sementara |

Catatan penting:

- **Dua bentuk error `422`:**
  - punya `errors` (map) → tampilkan di field terkait, mis.
    `errors["end_date"] = ["Jenis cuti Cuti Tahunan maksimal 12 hari per pengajuan."]`
  - `errors = null` → tampilkan `message` saja (contoh: kuota tidak cukup,
    tumpang tindih, rantai approval).
- **`403` tidak memicu auto-refresh** (bukan masalah token). Refresh hanya untuk
  `401`.
- Endpoint publik yang **tidak** memakai Bearer: `GET /health`,
  `POST /auth/login`, `POST /auth/refresh`, `POST /auth/forgot-password`,
  `POST /auth/reset-password`.
- Enum `error_code` lengkap di kode klien:
  `UNAUTHENTICATED`, `FORBIDDEN`, `ACCOUNT_INACTIVE`,
  `UNAUTHORIZED_LEAVE_APPROVAL`, `NOT_FOUND`, `LEAVE_ALREADY_DECIDED`,
  `VALIDATION_ERROR`, `INSUFFICIENT_LEAVE_BALANCE`, `LEAVE_PERIOD_INVALID`,
  `APPROVAL_CHAIN_UNAVAILABLE`, `TOO_MANY_REQUESTS`, `INTERNAL_SERVER_ERROR`,
  `SERVICE_UNAVAILABLE`, `METHOD_NOT_ALLOWED`, `BAD_REQUEST`.

### 6.1 Contoh pembungkus hasil (Result/Sealed class)

```kotlin
sealed interface ApiResult<out T> {
    data class Success<T>(val data: T, val meta: Meta?) : ApiResult<T>
    data class Failure(val httpCode: Int, val errorCode: String?, val message: String,
                        val fieldErrors: Map<String, List<String>>?, val exception: Throwable? = null)
        : ApiResult<Nothing>
    data object SessionExpired : ApiResult<Nothing>
    data object AccountInactive : ApiResult<Nothing>
}

suspend fun <T> call(block: suspend () -> ApiEnvelope<T>): ApiResult<T> = try {
    val res = block()
    if (res.status == "success") ApiResult.Success(res.data as T, res.meta)
    else ApiResult.Failure(200, res.errorCode, res.message, res.errors)
} catch (e: HttpException) {
    val body = e.response()?.errorBody()?.string().orEmpty()
    val err = runCatching { Json.decodeFromString<ApiEnvelope<T>>(body) }.getOrNull()
    when {
        err?.errorCode == "ACCOUNT_INACTIVE" -> ApiResult.AccountInactive
        e.code() == 401 -> ApiResult.SessionExpired        // Authenticator sudah menyerah
        else -> ApiResult.Failure(e.code(), err?.errorCode, err?.message ?: "Terjadi kesalahan.",
                                  err?.errors, e)
    }
} catch (e: IOException) {
    ApiResult.Failure(0, null, "Periksa koneksi internet Anda.", null, e)
}
```

---

## 7. Catatan per Modul

### 7.1 Auth

- **`roles`** berisi slug peran (array) yang dipakai untuk RBAC di UI:
  `super-admin`, `admin`, `general-manager`, `general-manager-hc`, `manager`,
  `staff`, `direktur`.
- **`permissions`** selalu `[]` (belum diresolusi server) — jangan bergantung
  padanya; gunakan `roles`.
- **`GET /auth/me`** cocok dipanggil saat aplikasi dibuka (cold start) untuk
  memastikan sesi masih sah sekaligus menyegarkan data user. Bila access token
  kadaluarsa, `Authenticator` otomatis me-refresh tanpa campur tangan UI.
- **Akun dinonaktifkan:** middleware auth bersifat stateless, sehingga access
  token yang sudah terbit tetap berlaku hingga kadaluarsa (±30 menit). Namun
  **refresh akan ditolak** dengan `403 ACCOUNT_INACTIVE`, jadi sesi akan berakhir
  paling lambat pada refresh berikutnya. Tangani kode ini dengan logout paksa.
- **Ganti password:** token yang sudah terbit **tidak** dicabut server, jadi
  pengguna tidak perlu login ulang setelah sukses.

### 7.2 Leaves

- **`status`** selalu berupa objek `{ value, label }`:
  gunakan `value` (`PENDING|APPROVED|REJECTED|CANCELLED`) untuk logika dan
  `label` ("Menunggu Persetujuan") untuk tampilan.
- **`can_decide`** = `true` hanya untuk approver pada tahap aktif →
  tampilkan tombol **Setujui / Tolak** berdasarkan field ini, bukan `roles`.
- **`progress`** (`current_step`/`total_steps`) untuk menampilkan stepper.
- **`histories`** = timeline (urut `action_at`), `actor` bisa `null`.
- **`GET /leaves`** hanya menampilkan pengajuan milik user login;
  `status` yang tidak dikenal **diabaikan** (bukan error).
- **`GET /leaves/all`** khusus `super-admin`/`admin`; `year` **selalu** diterapkan
  dengan default **tahun berjalan**, jadi kirim `year` eksplisit untuk tahun lain
  dan gunakan `from`/`to` untuk rentang tanggal.
- **`GET /leaves/{id}`** menyertakan `review_context` (sisa kuota pemohon +
  `team_conflicts`) **hanya** bila pengajuan sedang menunggu keputusan Anda.
- **Setelah `decide` berhasil:** periksa `status.value` pada response.
  Bila masih `PENDING` berarti pengajuan diteruskan ke atasan berikutnya
  (lihat `message` dan `current_approver`).
- **Pagination:** `page` (mulai 1) & `per_page` (default 10, maksimum 100);
  baca `meta.last_page` untuk penanda akhir daftar.
- **`attachment_url`** berupa URL absolut yang dilayani aplikasi Laravel
  (`HRIS_ATTACHMENT_BASE_URL`), **tanpa** Bearer token → dapat langsung dimuat
  Glide/Coil.

### 7.3 Konfigurasi Android untuk dev (HTTP cleartext & emulator)

Android 9+ memblokir `http://`. Untuk pengembangan tambahkan:

`res/xml/network_security_config.xml`

```xml
<?xml version="1.0" encoding="utf-8"?>
<network-security-config>
    <domain-config cleartextTrafficPermitted="true">
        <domain includeSubdomains="true">10.0.2.2</domain>   <!-- host dari emulator -->
        <domain includeSubdomains="true">127.0.0.1</domain>
        <domain includeSubdomains="true">localhost</domain>
    </domain-config>
</network-security-config>
```

`AndroidManifest.xml`

```xml
<application
    android:networkSecurityConfig="@xml/network_security_config"
    android:usesCleartextTraffic="true"   <!-- hanya untuk debug build -->
    ... >
```

Alamat host yang benar:

| Klien | Base URL |
|---|---|
| Emulator Android AVD | `http://10.0.2.2:8080/api/v1/` |
| Perangkat fisik (satu Wi-Fi) | `http://<IP-LAN-PC>:8080/api/v1/` |
| Genymotion | `http://10.0.3.2:8080/api/v1/` |

---

## 8. Alur Integrasi yang Disarankan

1. **Splash/Cold start** — bila refresh token tersimpan, panggil `GET /auth/me`
   (401 akan otomatis di-refresh). Sukses → beranda; gagal → halaman Login.
2. **Login** — `POST /auth/login` → simpan `access_token` (memori) &
   `refresh_token` (EncryptedSharedPreferences) → navigasi sesuai `roles`.
3. **Muat form pengajuan** — paralel: `GET /leaves/types`,
   `GET /leaves/balance`, `GET /leaves/colleagues`.
4. **Kirim pengajuan** — `POST /leaves` (multipart) → tampilkan `message`;
   tangani `422` sesuai `error_code`.
5. **Riwayat** — `GET /leaves?page=1&per_page=10` + pull-to-refresh.
6. **Mode atasan** — `GET /leaves/approvals` → `GET /leaves/{id}` (untuk
   `review_context`) → `PATCH /leaves/{id}/decide`.
7. **Rekap admin** — `GET /leaves/all` dengan filter.
8. **Logout** — `POST /auth/logout` (kirim `refresh_token`) → hapus token lokal →
   `SessionEvents.notifyExpired()`.

---

## 9. Verifikasi Cepat dari Terminal

```powershell
# 1) Health (publik)
curl.exe -s http://127.0.0.1:8080/api/v1/health

# 2) Login — simpan body ke file agar kutip JSON tidak diubah PowerShell
Set-Content -Path body.json -Value '{"username":"staff.infra","password":"rahasia123"}' -NoNewline
curl.exe -s -X POST http://127.0.0.1:8080/api/v1/auth/login `
  -H "Content-Type: application/json" --data-binary "@body.json"

# 3) Profil (Bearer)
curl.exe -s http://127.0.0.1:8080/api/v1/auth/me -H "Authorization: Bearer <ACCESS_TOKEN>"

# 4) Riwayat cuti + pagination
curl.exe -s "http://127.0.0.1:8080/api/v1/leaves?page=1&per_page=10" `
  -H "Authorization: Bearer <ACCESS_TOKEN>"

# 5) Ajukan cuti (multipart; JANGAN set Content-Type manual)
curl.exe -s -X POST http://127.0.0.1:8080/api/v1/leaves `
  -H "Authorization: Bearer <ACCESS_TOKEN>" `
  -F "leave_type_id=1" -F "start_date=2026-12-07" -F "end_date=2026-12-09" `
  -F "reason=Acara keluarga di luar kota." -F "attachment=@surat.pdf"
```

> **Tips PowerShell:** inline `-d '{"email":"..."}'` dapat berubah karena aturan
> quoting PowerShell. Selalu gunakan `--data-binary "@file.json"` (atau Postman).

**Import koleksi & spec:**

- Postman → `Import` → `File` → pilih **`postman_collection.json`**
  (atau `swagger.yaml`; Postman mendukung OpenAPI 3).
  Jalankan **Auth → POST /auth/login** lebih dahulu — collection variable
  `access_token` & `refresh_token` terisi otomatis.
- Swagger UI/editor: tempel isi `swagger.yaml` ke <https://editor.swagger.io>
  atau tambahkan `swagger.yaml` pada dokumentasi internal tim.

---

## 10. Checklist Integrasi

- [ ] `BASE_URL` **berakhir dengan `/`** dan memakai host yang benar
      (`10.0.2.2` untuk emulator AVD).
- [ ] `AuthInterceptor` **melewati** endpoint publik
      (`health`, `auth/login`, `auth/refresh`, `auth/forgot-password`,
      `auth/reset-password`).
- [ ] `Authenticator` bersifat **single-flight** (satu refresh untuk banyak `401`).
- [ ] Setiap login/refresh **menimpa** kedua token (rotasi refresh token).
- [ ] Access token hanya di memori; refresh token di `EncryptedSharedPreferences`.
- [ ] Menangani `401` (refresh gagal → login), `403 ACCOUNT_INACTIVE`
      (logout paksa), `422` (`errors` per-field **dan** `errors = null`).
- [ ] Multipart **tanpa** header `Content-Type` manual; nama file **berekstensi**;
      ukuran ≤ 2 MB.
- [ ] Semua tanggal dikirim `yyyy-MM-dd`; timestamp diparse ISO-8601
      (`OffsetDateTime`), bukan `SimpleDateFormat` tanpa zona.
- [ ] `writeTimeout` ≥ 60 detik untuk unggah lampiran.
- [ ] `network_security_config` (cleartext) dikonfigurasi **hanya untuk build debug**.
- [ ] Pagination memakai `meta.last_page`/`meta.total`, bukan menebak jumlah data.
- [ ] Tombol Setujui/Tolak ditampilkan berdasarkan `can_decide` (bukan `roles`).
- [ ] Token FCM didaftarkan ke `POST /device-tokens` setiap login, dihapus saat logout.

---

## 11. Notifikasi (Push & In-App)

Backend menyimpan notifikasi hasil persetujuan cuti (`leave.approved` /
`leave.rejected`) ke riwayat in-app. **Pengiriman push bersifat opsional** — pada
konfigurasi default (`NOTIFICATION_PUSH_ENABLED=false`) backend berjalan **tanpa
Firebase**, dan klien mengambil notifikasi via polling/badge (lihat §11.1).

Endpoint in-app (Bearer):

| Method | Path | Keterangan |
|---|---|---|
| POST | `device-tokens` | Daftarkan token FCM (`{ "token": "...", "platform": "android" }`) |
| DELETE | `device-tokens` | Hapus token FCM (mis. saat logout) |
| GET | `notifications?status=all\|unread&page=&per_page=` | Riwayat notifikasi + `meta` |
| GET | `notifications/unread-count` | Jumlah belum dibaca (untuk badge) |
| POST | `notifications/read-all` | Tandai semua sudah dibaca |
| PATCH | `notifications/{id}/read` | Tandai satu sudah dibaca |

- `data.deep_link` (mis. `mbahris://leave/9`) dipakai untuk membuka detail pengajuan.
- Endpoint webhook penerima notifikasi dari Laravel (`POST internal/notifications`)
  bersifat **internal** dan **tidak** dipanggil klien Android.

### 11.1 Mode in-app tanpa push (polling/badge)

Default backend berjalan tanpa Firebase. Klien **tidak perlu** FCM maupun
`device-tokens`; cukup polling notifikasi:

| Kebutuhan | Endpoint |
|---|---|
| Jumlah belum dibaca (badge/tab) | `GET notifications/unread-count` |
| Daftar notifikasi (mis. hanya belum dibaca) | `GET notifications?status=unread&page=1&per_page=20` |
| Tandai satu sudah dibaca | `PATCH notifications/{id}/read` |
| Tandai semua sudah dibaca | `POST notifications/read-all` |

Pola pemanggilan yang disarankan:

- Panggil `unread-count` **saat aplikasi dibuka/resume** (lifecycle `onResume`)
  dan/atau interval ringan (mis. 60–120 detik) **hanya ketika foreground**;
  hentikan saat background untuk menghemat baterai.
- Muat daftar (`GET notifications?status=unread`) saat pengguna membuka layar
  notifikasi; setelah dibaca panggil endpoint mark-as-read terkait.
- Karena tidak ada push OS, tampilkan notifikasi **in-app** (badge/banner/snackbar)
  dari hasil polling, bukan dari FCM.

> Bila kelak ingin push FCM (notifikasi saat aplikasi tertutup), aktifkan
> `NOTIFICATION_PUSH_ENABLED=true` + isi `FIREBASE_CREDENTIALS_PATH` di backend,
> lalu daftarkan token via `POST device-tokens` + `DELETE device-tokens` (saat
> logout).

---

## 12. Referensi

| Berkas | Isi |
|---|---|
| `swagger.yaml` | Kontrak OpenAPI 3.0 lengkap (24 operasi) + contoh request/response |
| `postman_collection.json` | 24 request siap dijalankan (Bearer otomatis + test script) |
| `API_BLUEPRINT_GO.md` | Blueprint arsitektur & kontrak API (source of truth) |
| `README.md` | Cara menjalankan server, konfigurasi, catatan skema database |






