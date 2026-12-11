-- 001_initial_schema.down.sql
DROP TABLE IF EXISTS drive_connections;
DROP TABLE IF EXISTS chat_messages;
DROP TABLE IF EXISTS processing_jobs;
DROP TABLE IF EXISTS chunks;
DROP TABLE IF EXISTS documents;
DROP TABLE IF EXISTS users;
DROP EXTENSION IF EXISTS vector;
DROP EXTENSION IF EXISTS "uuid-ossp";
