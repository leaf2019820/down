-- 文件下载器数据库结构（不含任何示例数据）
-- 说明：服务启动时会自动执行 AutoMigrate 补齐表与字段，
--       容器部署时无需手动导入本文件；库不存在时也会自动创建。
--       本文件同时挂载到 MySQL 容器的 /docker-entrypoint-initdb.d/ 做首次建表。

SET NAMES utf8mb4;
SET FOREIGN_KEY_CHECKS = 0;

CREATE TABLE IF NOT EXISTS `users` (
  `id` bigint UNSIGNED NOT NULL AUTO_INCREMENT,
  `email` varchar(255) NOT NULL,
  `username` varchar(64) NOT NULL,
  `password` longtext NOT NULL,
  `is_active` tinyint(1) DEFAULT 1,
  `is_admin` tinyint(1) DEFAULT 0,
  `storage_quota` bigint DEFAULT 0,
  `created_at` datetime(3) DEFAULT NULL,
  `updated_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `idx_email` (`email`),
  UNIQUE KEY `idx_username` (`username`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `files` (
  `id` bigint UNSIGNED NOT NULL AUTO_INCREMENT,
  `user_id` bigint UNSIGNED DEFAULT NULL,
  `filename` longtext,
  `storage_key` longtext NOT NULL,
  `provider` varchar(16) DEFAULT 'local',
  `size` bigint DEFAULT 0,
  `content_type` varchar(128) DEFAULT NULL,
  `thumbnail_key` text,
  `team_id` bigint UNSIGNED DEFAULT NULL,
  `sha256` varchar(64) DEFAULT NULL,
  `ref_count` bigint DEFAULT 1,
  `expires_at` datetime(3) DEFAULT NULL,
  `deleted_at` datetime(3) DEFAULT NULL,
  `created_at` datetime(3) DEFAULT NULL,
  `updated_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_files_user_id` (`user_id`),
  KEY `idx_files_deleted_at` (`deleted_at`),
  KEY `idx_files_team_id` (`team_id`),
  KEY `idx_files_sha256` (`sha256`),
  KEY `idx_files_expires_at` (`expires_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `download_tasks` (
  `id` varchar(36) NOT NULL,
  `user_id` bigint UNSIGNED DEFAULT NULL,
  `url` text NOT NULL,
  `filename` longtext NOT NULL,
  `status` varchar(16) DEFAULT '排队中',
  `progress` bigint DEFAULT 0,
  `speed` double DEFAULT 0,
  `file_size` bigint DEFAULT 0,
  `downloaded` bigint DEFAULT 0,
  `resume_url` text,
  `error_message` text,
  `retry_count` bigint DEFAULT 0,
  `file_id` bigint UNSIGNED DEFAULT NULL,
  `dedup_of` bigint UNSIGNED DEFAULT NULL,
  `created_at` datetime(3) DEFAULT NULL,
  `started_at` datetime(3) DEFAULT NULL,
  `completed_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_download_tasks_user_id` (`user_id`),
  KEY `idx_download_tasks_status` (`status`),
  KEY `idx_download_tasks_file_id` (`file_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `shares` (
  `id` bigint UNSIGNED NOT NULL AUTO_INCREMENT,
  `token` varchar(32) NOT NULL,
  `file_id` bigint UNSIGNED NOT NULL,
  `user_id` bigint UNSIGNED DEFAULT NULL,
  `expires_at` datetime(3) DEFAULT NULL,
  `max_down` bigint DEFAULT 0,
  `down_count` bigint DEFAULT 0,
  `password` longtext,
  `created_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `idx_shares_token` (`token`),
  KEY `idx_shares_file_id` (`file_id`),
  KEY `idx_shares_user_id` (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `scheduled_tasks` (
  `id` bigint UNSIGNED NOT NULL AUTO_INCREMENT,
  `user_id` bigint UNSIGNED DEFAULT NULL,
  `name` longtext NOT NULL,
  `url` text NOT NULL,
  `cron` varchar(64) NOT NULL,
  `enabled` tinyint(1) DEFAULT 1,
  `last_run_at` datetime(3) DEFAULT NULL,
  `last_error` text,
  `run_count` bigint DEFAULT 0,
  `created_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_scheduled_tasks_user_id` (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `api_keys` (
  `id` bigint UNSIGNED NOT NULL AUTO_INCREMENT,
  `user_id` bigint UNSIGNED NOT NULL,
  `name` varchar(64) NOT NULL,
  `key_hash` varchar(64) NOT NULL,
  `prefix` varchar(12) NOT NULL,
  `last_used_at` datetime(3) DEFAULT NULL,
  `revoked` tinyint(1) DEFAULT 0,
  `created_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `idx_api_keys_key_hash` (`key_hash`),
  KEY `idx_api_keys_user_id` (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `verification_codes` (
  `id` bigint UNSIGNED NOT NULL AUTO_INCREMENT,
  `email` varchar(255) NOT NULL,
  `code` varchar(10) NOT NULL,
  `is_used` tinyint(1) DEFAULT 0,
  `attempts` bigint DEFAULT 0,
  `expires_at` datetime(3) NOT NULL,
  `created_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_verification_codes_email` (`email`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `settings` (
  `id` bigint UNSIGNED NOT NULL AUTO_INCREMENT,
  `setting_key` varchar(64) NOT NULL,
  `setting_value` text NOT NULL,
  `description` text,
  `secret` tinyint(1) DEFAULT 0,
  `updated_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `idx_settings_setting_key` (`setting_key`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `cleanup_logs` (
  `id` bigint UNSIGNED NOT NULL AUTO_INCREMENT,
  `file_path` longtext NOT NULL,
  `file_size` bigint DEFAULT NULL,
  `task_id` varchar(36) DEFAULT NULL,
  `reason` varchar(16) NOT NULL,
  `cleaned_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `teams` (
  `id` bigint UNSIGNED NOT NULL AUTO_INCREMENT,
  `name` varchar(64) NOT NULL,
  `owner_id` bigint UNSIGNED NOT NULL,
  `description` text,
  `created_at` datetime(3) DEFAULT NULL,
  `updated_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_teams_owner_id` (`owner_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `team_members` (
  `id` bigint UNSIGNED NOT NULL AUTO_INCREMENT,
  `team_id` bigint UNSIGNED NOT NULL,
  `user_id` bigint UNSIGNED NOT NULL,
  `role` varchar(16) DEFAULT 'member',
  `created_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `idx_team_user` (`team_id`,`user_id`),
  KEY `idx_team_members_user_id` (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `stat_daily` (
  `id` bigint UNSIGNED NOT NULL AUTO_INCREMENT,
  `date` varchar(10) NOT NULL,
  `downloads` bigint DEFAULT 0,
  `bytes_in` bigint DEFAULT 0,
  `bytes_out` bigint DEFAULT 0,
  `new_users` bigint DEFAULT 0,
  `updated_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `idx_stat_daily_date` (`date`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

SET FOREIGN_KEY_CHECKS = 1;

