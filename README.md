# Personal Document AI

A production-quality, Go-based Retrieval-Augmented Generation (RAG) application that lets you upload personal documents, index them, and ask natural-language questions about their contents.

## Features

- Upload PDF, DOCX, TXT, CSV, XLSX documents
- Scanned PDF support via OCR (Tesseract)
- Google Drive integration with incremental sync
- Local LLM inference via Ollama (Qwen3.5 / any OpenAI-compatible model)
- Semantic + exact-match hybrid search using pgvector
- Answers with document citations (filename, page number, excerpt)
- Background document processing (non-blocking uploads)
- Multi-document questions ("calculate total salary from all employers")

## Quick Start

### Prerequisites

- Go 1.23+
- Docker & Docker Compose
- Ollama (for local LLM inference)

### 1. Clone & configure

```bash
git clone https://github.com/youruser/personal-document-ai
cd personal-document-ai
cp .env.example .env
# Edit .env with your settings
```

### 2. Start infrastructure

```bash
make docker-up
```

This starts PostgreSQL (with pgvector) and Ollama.

### 3. Pull Ollama models

```bash
make ollama-pull
```

This pulls `qwen2.5:7b` (LLM) and `snowflake-arctic-embed:137m` (embeddings). You can configure different models in `.env`.

### 4. Run migrations

```bash
make migrate-up
```

### 5. Start the server

```bash
make run
```

The API is now available at `http://localhost:8080`.

### 6. Upload a document and ask a question

```bash
# Upload your PAN card PDF
curl -X POST http://localhost:8080/api/v1/documents/upload \
  -H "Authorization: Bearer your-jwt-token" \
  -F "file=@PAN_Card.pdf"

# Ask a question
curl -X POST http://localhost:8080/api/v1/chat/ask \
  -H "Authorization: Bearer your-jwt-token" \
  -H "Content-Type: application/json" \
  -d '{"question": "What is my PAN card number?"}'
```

## Architecture

See [docs/architecture.md](docs/architecture.md) for a detailed architecture overview.

## API Documentation

See [docs/api.md](docs/api.md) for full API reference.

## Setup Guide

See [docs/setup.md](docs/setup.md) for detailed setup instructions including Google Drive integration.

## Makefile Commands

```
make run          # Start the server
make build        # Build the binary
make test         # Run tests
make docker-up    # Start Docker services
make docker-down  # Stop Docker services
make migrate-up   # Apply migrations
make migrate-down # Rollback last migration
make ollama-pull  # Pull required Ollama models
make lint         # Run linters
make fmt          # Format code
```

## Environment Variables

See [.env.example](.env.example) for all available configuration options.

## Google Drive Integration

To connect Google Drive:

1. Create a Google Cloud project and enable the Drive API
2. Create OAuth 2.0 credentials (Web Application type)
3. Set `GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET` in `.env`
4. Visit `GET /api/v1/drive/connect` to start the OAuth flow

See [docs/setup.md](docs/setup.md#google-drive) for detailed instructions.

## Security

This application handles sensitive personal documents. See [docs/setup.md](docs/setup.md#security) for security considerations and hardening steps.

## License

MIT
