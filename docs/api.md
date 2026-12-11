# API Reference

Base URL: `http://localhost:8080`

All protected endpoints require: `Authorization: Bearer <jwt-token>`

---

## Health

### GET /health
Returns server status.

**Response 200:**
```json
{"status": "ok"}
```

---

## Authentication

### POST /api/v1/auth/register
Register a new user.

**Body:**
```json
{"email": "user@example.com", "password": "mypassword123"}
```

**Response 201:**
```json
{"token": "eyJ...", "user_id": "uuid", "email": "user@example.com"}
```

### POST /api/v1/auth/login
Log in and get a JWT.

**Body:**
```json
{"email": "user@example.com", "password": "mypassword123"}
```

**Response 200:**
```json
{"token": "eyJ...", "user_id": "uuid", "email": "user@example.com"}
```

---

## Documents

### POST /api/v1/documents/upload
Upload a document for indexing (multipart/form-data).

**Form field:** `file` (PDF, DOCX, TXT, CSV, XLSX — max 50MB)

**Response 202:**
```json
{
  "document_id": "uuid",
  "filename": "PAN_Card.pdf",
  "status": "pending",
  "message": "document upload accepted; indexing started in background"
}
```

**Errors:**
- `400` — invalid file type or too large
- `409` — duplicate document (same content hash)

### GET /api/v1/documents
List all indexed documents.

**Response 200:**
```json
{
  "documents": [{
    "id": "uuid", "original_name": "PAN_Card.pdf",
    "status": "indexed", "page_count": 1, "chunk_count": 3,
    "created_at": "2024-01-01T00:00:00Z"
  }],
  "count": 1
}
```

### GET /api/v1/documents/:id
Get a single document.

### DELETE /api/v1/documents/:id
Delete a document and all its chunks/embeddings.

### POST /api/v1/documents/:id/reindex
Re-process and re-index an existing document.

---

## Question Answering

### POST /api/v1/chat/ask
Ask a question about your documents.

**Body:**
```json
{"question": "What is my PAN card number?"}
```

**Response 200 (answer found):**
```json
{
  "answer": "Your PAN number is ABCDE1234F.",
  "evidence_found": true,
  "sources": [
    {
      "document_id": "uuid",
      "document": "PAN_Card.pdf",
      "page": 1,
      "excerpt": "Permanent Account Number: ABCDE1234F",
      "score": 0.94
    }
  ]
}
```

**Response 200 (answer not found):**
```json
{
  "answer": "I couldn't find this information in your connected documents.",
  "evidence_found": false,
  "sources": []
}
```

### GET /api/v1/chat/history?limit=50
Return chat history (most recent first).

---

## Google Drive

### GET /api/v1/drive/connect
Redirect to Google OAuth consent screen.

### GET /api/v1/drive/callback
OAuth callback (handled automatically by Google redirect).

### POST /api/v1/drive/sync
Trigger a manual Drive sync (runs in background).

**Response 202:**
```json
{"message": "Drive sync started"}
```

### GET /api/v1/drive/status
Check Drive connection status.

**Response 200:**
```json
{"connected": true, "last_sync_at": "2024-01-01T00:00:00Z", "sync_status": "idle"}
```

### POST /api/v1/drive/disconnect
Remove Drive connection.

---

## Settings

### GET /api/v1/settings
Get current configuration.

**Response 200:**
```json
{
  "llm_model": "qwen2.5:7b",
  "embedding_model": "snowflake-arctic-embed:137m",
  "chunk_size": 512,
  "chunk_overlap": 64,
  "top_k": 5,
  "drive_connected": false
}
```

### PUT /api/v1/settings
Settings are managed via environment variables.

---

## Error Format

All errors return:
```json
{"error": "human-readable message"}
```
