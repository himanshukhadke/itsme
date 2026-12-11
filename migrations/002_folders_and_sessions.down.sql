-- Rollback migration 002
ALTER TABLE chat_messages DROP COLUMN IF EXISTS session_id;
DROP TABLE IF EXISTS chat_sessions;
DROP INDEX IF EXISTS idx_documents_folder;
ALTER TABLE documents DROP COLUMN IF EXISTS folder_name;
