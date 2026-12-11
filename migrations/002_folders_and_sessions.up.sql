-- Migration 002: folder support for documents + chat sessions

-- 1. Add folder_name to documents
ALTER TABLE documents ADD COLUMN folder_name VARCHAR(255) NOT NULL DEFAULT '';
CREATE INDEX idx_documents_folder ON documents(user_id, folder_name);

-- 2. Chat sessions table
CREATE TABLE chat_sessions (
    id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title       VARCHAR(500) NOT NULL DEFAULT 'New Chat',
    folder_name VARCHAR(255) NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_chat_sessions_user ON chat_sessions(user_id, updated_at DESC);

-- 3. Add session_id to chat_messages (nullable for existing rows)
ALTER TABLE chat_messages ADD COLUMN session_id UUID REFERENCES chat_sessions(id) ON DELETE CASCADE;
CREATE INDEX idx_chat_messages_session ON chat_messages(session_id, created_at ASC);
