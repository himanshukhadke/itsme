# Setup Guide

## Prerequisites

- Go 1.23+
- Docker & Docker Compose
- (Optional) Tesseract OCR + pdftoppm for scanned PDFs

## Local Development

### 1. Configure environment

```bash
cp .env.example .env
# Edit .env:
# - Set a strong JWT_SECRET (e.g. openssl rand -hex 32)
# - Adjust models if needed
```

### 2. Start infrastructure

```bash
make docker-up
```

This starts:
- PostgreSQL 16 with pgvector extension
- Ollama (local LLM server)

### 3. Pull Ollama models

```bash
make ollama-pull
```

This downloads:
- `qwen2.5:7b` — the question-answering LLM (~4.7GB)
- `snowflake-arctic-embed:137m` — the embedding model (~137MB)

For slower machines or less disk space, try `qwen2.5:3b` instead (set `LLM_MODEL=qwen2.5:3b`).

### 4. Apply database migrations

```bash
make migrate-up
```

### 5. Start the server

```bash
make run
```

The server starts at `http://localhost:8080`.

### 6. Register & get a token

```bash
curl -X POST http://localhost:8080/api/v1/auth/register \
  -H "Content-Type: application/json" \
  -d '{"email":"you@example.com","password":"yourpassword123"}'
```

Response:
```json
{"token": "eyJ...", "user_id": "..."}
```

Save the token: `export TOKEN=eyJ...`

### 7. Upload a document

```bash
curl -X POST http://localhost:8080/api/v1/documents/upload \
  -H "Authorization: Bearer $TOKEN" \
  -F "file=@/path/to/PAN_Card.pdf"
```

The document is processed asynchronously. Poll status with:

```bash
curl -H "Authorization: Bearer $TOKEN" \
  http://localhost:8080/api/v1/documents
```

Wait until `"status": "indexed"`.

### 8. Ask a question

```bash
curl -X POST http://localhost:8080/api/v1/chat/ask \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"question": "What is my PAN card number?"}'
```

---

## Google Drive Integration

### Setup

1. Go to [Google Cloud Console](https://console.cloud.google.com)
2. Create a project (or use an existing one)
3. Enable the **Google Drive API**
4. Go to **APIs & Services → Credentials**
5. Create **OAuth 2.0 Client ID** (Application type: Web application)
6. Add Authorized redirect URI: `http://localhost:8080/api/v1/drive/callback`
7. Download the credentials JSON

### Configure

In `.env`:
```
GOOGLE_CLIENT_ID=your-client-id.apps.googleusercontent.com
GOOGLE_CLIENT_SECRET=your-client-secret
GOOGLE_REDIRECT_URL=http://localhost:8080/api/v1/drive/callback
GOOGLE_TOKEN_ENCRYPTION_KEY=exactly-32-bytes-string-here!!!
```

**Important:** `GOOGLE_TOKEN_ENCRYPTION_KEY` must be exactly 32 characters for AES-256.

### Connect

```bash
# In a browser, open:
curl -v -H "Authorization: Bearer $TOKEN" \
  http://localhost:8080/api/v1/drive/connect
# Follow the redirect to Google's OAuth screen
```

After authorization, Drive files are automatically synced.

### Sync

```bash
curl -X POST -H "Authorization: Bearer $TOKEN" \
  http://localhost:8080/api/v1/drive/sync
```

---

## Security

### Production Checklist

- [ ] Set a long, random `JWT_SECRET` (min 32 chars)
- [ ] Set a 32-char `GOOGLE_TOKEN_ENCRYPTION_KEY`
- [ ] Restrict `DATABASE_URL` to a specific user with limited permissions
- [ ] Run behind a reverse proxy with TLS (nginx/caddy)
- [ ] Set `APP_ENV=production` (disables Gin debug mode)
- [ ] Never commit `.env` to version control

### Data Privacy

This application runs entirely locally by default:
- LLM inference via Ollama (no data sent to cloud)
- Documents stored on local filesystem
- Embeddings stored in local PostgreSQL

---

## OCR for Scanned PDFs

Install system dependencies:

```bash
# macOS
brew install tesseract poppler

# Ubuntu/Debian
apt-get install tesseract-ocr poppler-utils
```

Tesseract and pdftoppm are used automatically for pages with no extractable text.

---

## Troubleshooting

**"ollama: HTTP 500" on first question**
Ollama hasn't loaded the model yet. Run `make ollama-pull` and wait for download to complete.

**"embedding: HTTP 404"**
The embedding model isn't pulled. Run: `docker compose exec ollama ollama pull snowflake-arctic-embed:137m`

**"no text extracted from PDF"**
The PDF is scanned. Install tesseract and poppler-utils (see OCR section above).

**JWT token invalid**
Tokens expire after 24 hours by default. Log in again to get a fresh token.

**Database migration fails**
Ensure pgvector extension is installed: `docker compose exec db psql -U docai -c "CREATE EXTENSION IF NOT EXISTS vector;"`
