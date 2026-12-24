-- 分享审核新增 reused：正文小改动时复用上一轮结论。status 仍为 VARCHAR(24)，仅更新注释。可重复执行。

SELECT IF(
  (SELECT COUNT(*) FROM information_schema.COLUMNS
   WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'note_shares' AND COLUMN_NAME = 'status') = 0,
  'SELECT 1',
  'ALTER TABLE note_shares MODIFY COLUMN status VARCHAR(24) NOT NULL COMMENT ''pending | approved | rejected | taken_down | reused'''
) INTO @__note_share_reused_sql;
PREPARE __note_share_reused_stmt FROM @__note_share_reused_sql;
EXECUTE __note_share_reused_stmt;
DEALLOCATE PREPARE __note_share_reused_stmt;
