FROM golang:1.23-alpine AS builder

RUN apk add --no-cache git ca-certificates

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o /bin/server ./cmd/server

FROM alpine:3.19
RUN apk add --no-cache ca-certificates tesseract-ocr tesseract-ocr-data-eng poppler-utils

WORKDIR /app
COPY --from=builder /bin/server /app/server

RUN addgroup -S docai && adduser -S docai -G docai
RUN mkdir -p /data/documents && chown docai:docai /data/documents
USER docai

EXPOSE 8080
ENTRYPOINT ["/app/server"]
