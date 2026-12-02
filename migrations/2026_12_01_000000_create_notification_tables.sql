-- ---------------------------------------------------------------------------
-- Fitur Notifikasi (milik API Go) — API_BLUEPRINT_GO.md §6.7
--
-- Tabel ini MILIK API Go dan TIDAK menyentuh tabel Laravel yang sudah ada.
-- API Go tidak menjalankan migrasi otomatis secara default; jalankan file ini
-- secara manual, ATAU set NOTIFICATION_AUTO_MIGRATE=true untuk membuatnya saat
-- startup (khusus lingkungan pengembangan).
--
--   mysql -u root mba_hris < migrations/2026_12_01_000000_create_notification_tables.sql
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS `app_notifications` (
  `id`             BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `user_id`        BIGINT UNSIGNED NOT NULL,
  `event_id`       VARCHAR(191) NOT NULL,
  `event`          VARCHAR(100) NOT NULL DEFAULT '',
  `title`          VARCHAR(255) NOT NULL DEFAULT '',
  `body`           TEXT NULL,
  `reference_type` VARCHAR(50) NULL,
  `reference_id`   BIGINT UNSIGNED NULL,
  `data`           JSON NULL,
  `read_at`        TIMESTAMP NULL DEFAULT NULL,
  `pushed_at`      TIMESTAMP NULL DEFAULT NULL,
  `push_error`     VARCHAR(255) NULL,
  `created_at`     TIMESTAMP NULL DEFAULT NULL,
  `updated_at`     TIMESTAMP NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_app_notifications_event_id` (`event_id`),
  KEY `idx_app_notifications_user` (`user_id`),
  KEY `idx_app_notifications_user_read` (`user_id`, `read_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `device_tokens` (
  `id`           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `user_id`      BIGINT UNSIGNED NOT NULL,
  `platform`     VARCHAR(20) NOT NULL DEFAULT 'android',
  `token`        VARCHAR(255) NOT NULL,
  `last_seen_at` TIMESTAMP NULL DEFAULT NULL,
  `created_at`   TIMESTAMP NULL DEFAULT NULL,
  `updated_at`   TIMESTAMP NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_device_tokens_token` (`token`),
  KEY `idx_device_tokens_user` (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
