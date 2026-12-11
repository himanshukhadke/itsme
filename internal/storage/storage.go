package storage

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
)

// LocalStorage stores uploaded files on the local filesystem.
type LocalStorage struct {
	basePath string
}

func NewLocalStorage(basePath string) (*LocalStorage, error) {
	if err := os.MkdirAll(basePath, 0750); err != nil {
		return nil, fmt.Errorf("create storage dir: %w", err)
	}
	return &LocalStorage{basePath: basePath}, nil
}

// Save stores a file and returns its storage path.
func (s *LocalStorage) Save(userID uuid.UUID, filename string, r io.Reader) (string, error) {
	// Organise by user ID and date
	dir := filepath.Join(s.basePath, userID.String(), time.Now().Format("2006/01"))
	if err := os.MkdirAll(dir, 0750); err != nil {
		return "", fmt.Errorf("create user dir: %w", err)
	}

	// Use a UUID-prefixed name to prevent collisions and path traversal
	safeName := uuid.New().String() + "_" + filepath.Base(filename)
	fullPath := filepath.Join(dir, safeName)

	f, err := os.Create(fullPath)
	if err != nil {
		return "", fmt.Errorf("create file: %w", err)
	}
	defer f.Close()

	if _, err := io.Copy(f, r); err != nil {
		os.Remove(fullPath) //nolint:errcheck
		return "", fmt.Errorf("write file: %w", err)
	}

	return fullPath, nil
}

// Delete removes a stored file.
func (s *LocalStorage) Delete(storagePath string) error {
	// Safety check: ensure the file is within basePath
	abs, err := filepath.Abs(storagePath)
	if err != nil {
		return err
	}
	base, err := filepath.Abs(s.basePath)
	if err != nil {
		return err
	}
	if len(abs) <= len(base) || abs[:len(base)] != base {
		return fmt.Errorf("storage path outside base: %s", storagePath)
	}
	return os.Remove(abs)
}

// Open returns a reader for a stored file.
func (s *LocalStorage) Open(storagePath string) (*os.File, error) {
	abs, err := filepath.Abs(storagePath)
	if err != nil {
		return nil, err
	}
	base, err := filepath.Abs(s.basePath)
	if err != nil {
		return nil, err
	}
	if len(abs) <= len(base) || abs[:len(base)] != base {
		return nil, fmt.Errorf("storage path outside base: %s", storagePath)
	}
	return os.Open(abs)
}
