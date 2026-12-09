-- 网页分享快照、每日篇数额度、阅读去重；用户每日可分享上限。可重复执行。

SELECT IF(
  (SELECT COUNT(*) FROM information_schema.COLUMNS
   WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'users' AND COLUMN_NAME = 'share_daily_limit') = 0,
  'ALTER TABLE users ADD COLUMN share_daily_limit INT NOT NULL DEFAULT 10 COMMENT ''每日可网页分享笔记篇数上限''',
  'SELECT 1'
) INTO @__note_migrate_sql;
PREPARE __note_migrate_stmt FROM @__note_migrate_sql;
EXECUTE __note_migrate_stmt;
DEALLOCATE PREPARE __note_migrate_stmt;

CREATE TABLE IF NOT EXISTS note_shares (
  id BIGINT PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT NOT NULL,
  note_id VARCHAR(64) NOT NULL,
  title VARCHAR(512) NOT NULL,
  content_md MEDIUMTEXT NOT NULL,
  content_text MEDIUMTEXT NOT NULL,
  assets_json JSON NOT NULL,
  card_image_url VARCHAR(1024) NULL,
  card_image_key VARCHAR(512) NULL,
  author_name VARCHAR(128) NOT NULL,
  author_avatar_url VARCHAR(1024) NOT NULL DEFAULT '',
  status VARCHAR(24) NOT NULL COMMENT 'pending | approved | rejected | taken_down',
  render_status VARCHAR(24) NOT NULL DEFAULT 'queued' COMMENT 'queued | rendering | ready | failed',
  render_attempts INT NOT NULL DEFAULT 0,
  ai_pass TINYINT(1) NULL,
  ai_reason VARCHAR(512) NOT NULL DEFAULT '',
  ai_reviewed_at DATETIME(3) NULL,
  view_count BIGINT NOT NULL DEFAULT 0,
  allow_repost TINYINT(1) NOT NULL DEFAULT 1,
  schema_version INT NOT NULL DEFAULT 1,
  render_theme VARCHAR(32) NOT NULL DEFAULT 'qingyu_light',
  shared_at DATETIME(3) NOT NULL,
  created_at DATETIME(3) NOT NULL,
  updated_at DATETIME(3) NOT NULL,
  UNIQUE KEY uk_note_shares_user_note (user_id, note_id),
  KEY idx_note_shares_status_shared (status, shared_at),
  KEY idx_note_shares_user_shared (user_id, shared_at),
  KEY idx_note_shares_render (render_status, updated_at),
  CONSTRAINT fk_note_shares_user FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS note_share_quota_days (
  user_id BIGINT NOT NULL,
  day DATE NOT NULL,
  note_id VARCHAR(64) NOT NULL,
  created_at DATETIME(3) NOT NULL,
  PRIMARY KEY (user_id, day, note_id),
  KEY idx_note_share_quota_user_day (user_id, day),
  CONSTRAINT fk_note_share_quota_user FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS note_share_view_hits (
  share_id BIGINT NOT NULL,
  ip_hash CHAR(64) NOT NULL,
  window_start DATETIME(3) NOT NULL,
  created_at DATETIME(3) NOT NULL,
  PRIMARY KEY (share_id, ip_hash, window_start),
  KEY idx_note_share_view_hits_created (created_at),
  CONSTRAINT fk_note_share_view_hits_share FOREIGN KEY (share_id) REFERENCES note_shares (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
