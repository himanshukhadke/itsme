# Architecture

## Overview

Personal Document AI uses a Retrieval-Augmented Generation (RAG) architecture with two main pipelines.

```
┌─────────────────────────────────────────────────────────────────────┐
│                        REST API (Gin)                                │
│  POST /upload  POST /chat/ask  GET /drive/connect  ...               │
└──────────────────────┬──────────────────────────────────────────────┘
                       │
           ┌───────────▼───────────┐
           │  Document Upload      │
           │  - Validate           │
           │  - Store file         │
           │  - Enqueue job        │
           └───────────┬───────────┘
                       │  (async)
           ┌───────────▼───────────┐
           │  Background Worker    │
           │  - Poll job queue     │
           │  - Process N parallel │
           └───────────┬───────────┘
                       │
           ┌───────────▼───────────┐
           │  Document Processor   │
           │  1. Parse text        │
           │  2. Chunk             │
           │  3. Embed chunks      │
           │  4. Store in pgvector │
           └───────────────────────┘

           ┌───────────────────────┐
           │  Question Answering   │
           │  1. Embed question    │
           │  2. Vector search     │◄─── pgvector (cosine similarity)
           │  3. Keyword search    │◄─── PostgreSQL full-text
           │  4. Merge & rank      │
           │  5. Build prompt      │
           │  6. LLM completion    │◄─── Ollama / OpenAI-compat
           │  7. Return answer     │
           │     + citations       │
           └───────────────────────┘
```

## Component Map

| Package | Responsibility |
|---|---|
| `cmd/server` | Entry point, dependency injection, graceful shutdown |
| `internal/config` | Environment-based configuration |
| `internal/database` | PostgreSQL pool, migrations, all SQL queries |
| `internal/models` | Shared domain types |
| `internal/document/parser` | PDF, DOCX, TXT, CSV, XLSX text extraction + OCR |
| `internal/document/chunker` | Sentence-aware overlapping chunker |
| `internal/document/processor` | Orchestrates parse → chunk → embed → store |
| `internal/embedding` | Ollama & OpenAI-compatible embedding clients |
| `internal/llm` | Ollama & OpenAI-compatible LLM chat clients |
| `internal/rag/retriever` | Hybrid vector + keyword search |
| `internal/rag/prompt` | System/user prompt builder |
| `internal/rag/pipeline` | End-to-end RAG pipeline |
| `internal/storage` | Local filesystem document storage |
| `internal/drive` | Google Drive OAuth + file sync |
| `internal/worker` | Background job processing with semaphore concurrency |
| `internal/api/handlers` | HTTP handlers (health, auth, documents, chat, drive, settings) |
| `internal/api/middleware` | JWT auth, logging, recovery |
| `internal/api/routes` | Route registration |

## Database Schema

```
users ──┬── documents ──── chunks (embedding: vector(768))
        │       │
        │       └── processing_jobs
        │
        ├── chat_messages
        └── drive_connections
```

## Hybrid Search

For every question, the system runs two searches in parallel:

1. **Vector search** (pgvector cosine similarity): semantic understanding — "earnings from previous employers" matches "salary" in a pay slip.
2. **Keyword/full-text search** (PostgreSQL `tsvector`): exact identifier matching — PAN numbers, Aadhaar, policy numbers, account numbers.

Results are merged, deduplicated, and ranked by similarity score.

## Security Design

- **JWT authentication** for all API calls
- **User-scoped data isolation**: all queries filter by `user_id`
- **AES-256-GCM encryption** for stored Google OAuth tokens
- **Path traversal prevention** in storage layer
- **File type validation** by extension + MIME type
- **No LLM hallucination of personal data**: strict system prompt forbids inventing identifiers

## Extending the LLM/Embedding

Set `OPENAI_BASE_URL`, `OPENAI_API_KEY`, `OPENAI_LLM_MODEL`, and `OPENAI_EMBEDDING_MODEL` to switch to any OpenAI-compatible API (e.g. LM Studio, llama.cpp server).
