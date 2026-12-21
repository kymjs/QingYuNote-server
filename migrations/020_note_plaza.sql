-- 笔记广场：排序时间、完整载荷、转存记录。可重复执行。
-- 历史分享 plaza_ranked_at 保持 NULL，不回填进广场。

SELECT IF(
  (SELECT COUNT(*) FROM information_schema.COLUMNS
   WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'note_shares' AND COLUMN_NAME = 'note_type') = 0,
  'ALTER TABLE note_shares ADD COLUMN note_type INT NOT NULL DEFAULT 1 COMMENT ''1 markdown 2 flowchart''',
  'SELECT 1'
) INTO @__plaza_sql;
PREPARE __plaza_stmt FROM @__plaza_sql;
EXECUTE __plaza_stmt;
DEALLOCATE PREPARE __plaza_stmt;

SELECT IF(
  (SELECT COUNT(*) FROM information_schema.COLUMNS
   WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'note_shares' AND COLUMN_NAME = 'payload_json') = 0,
  'ALTER TABLE note_shares ADD COLUMN payload_json JSON NULL COMMENT ''转存用原始笔记载荷''',
  'SELECT 1'
) INTO @__plaza_sql;
PREPARE __plaza_stmt FROM @__plaza_sql;
EXECUTE __plaza_stmt;
DEALLOCATE PREPARE __plaza_stmt;

SELECT IF(
  (SELECT COUNT(*) FROM information_schema.COLUMNS
   WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'note_shares' AND COLUMN_NAME = 'plaza_ranked_at') = 0,
  'ALTER TABLE note_shares ADD COLUMN plaza_ranked_at DATETIME(3) NULL COMMENT ''仅主动网页分享时更新''',
  'SELECT 1'
) INTO @__plaza_sql;
PREPARE __plaza_stmt FROM @__plaza_sql;
EXECUTE __plaza_stmt;
DEALLOCATE PREPARE __plaza_stmt;

SELECT IF(
  (SELECT COUNT(*) FROM information_schema.COLUMNS
   WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'note_shares' AND COLUMN_NAME = 'repost_count') = 0,
  'ALTER TABLE note_shares ADD COLUMN repost_count BIGINT NOT NULL DEFAULT 0',
  'SELECT 1'
) INTO @__plaza_sql;
PREPARE __plaza_stmt FROM @__plaza_sql;
EXECUTE __plaza_stmt;
DEALLOCATE PREPARE __plaza_stmt;

SELECT IF(
  (SELECT COUNT(*) FROM information_schema.STATISTICS
   WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'note_shares' AND INDEX_NAME = 'idx_note_shares_plaza_rank') = 0,
  'ALTER TABLE note_shares ADD KEY idx_note_shares_plaza_rank (status, plaza_ranked_at)',
  'SELECT 1'
) INTO @__plaza_sql;
PREPARE __plaza_stmt FROM @__plaza_sql;
EXECUTE __plaza_stmt;
DEALLOCATE PREPARE __plaza_stmt;

CREATE TABLE IF NOT EXISTS note_share_reposts (
  user_id BIGINT NOT NULL,
  share_id BIGINT NOT NULL,
  created_note_id VARCHAR(64) NOT NULL DEFAULT '',
  created_at DATETIME(3) NOT NULL,
  PRIMARY KEY (user_id, share_id),
  KEY idx_note_share_reposts_share (share_id),
  CONSTRAINT fk_note_share_reposts_user FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
  CONSTRAINT fk_note_share_reposts_share FOREIGN KEY (share_id) REFERENCES note_shares (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
