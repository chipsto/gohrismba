# Migrations

Folder ini berisi migrasi SQL **opsional** untuk tabel milik API Go.

API Go **tidak menjalankan migrasi / tidak mengubah skema** tabel Laravel.
Perubahan skema database Laravel tetap menjadi tanggung jawab aplikasi Laravel
(`C:\Laravel-hris`).

| Berkas | Isi |
|---|---|
| `2026_12_01_000000_create_notification_tables.sql` | Tabel `app_notifications` & `device_tokens` untuk fitur notifikasi (§6.7 blueprint) |

Jalankan manual, mis.:

```powershell
& 'C:\xampp\mysql\bin\mysql.exe' -u root mba_hris < migrations\2026_12_01_000000_create_notification_tables.sql
```

Alternatif khusus pengembangan: set `NOTIFICATION_AUTO_MIGRATE=true` agar API Go
membuat kedua tabel tersebut saat startup (tetap **hanya** tabel milik Go).

Bila kelak ingin mengelola perubahan *baru* milik Go (mis. tabel `refresh_tokens`),
gunakan `golang-migrate` dengan arah one-way yang sinkron terhadap migrasi Laravel.

