package drive

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/personal-document-ai/internal/config"
	"github.com/personal-document-ai/internal/database"
	"github.com/personal-document-ai/internal/models"
	"github.com/rs/zerolog"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	drive "google.golang.org/api/drive/v3"
	"google.golang.org/api/option"
)

var driveScopes = []string{
	drive.DriveReadonlyScope,
}

// Service manages Google Drive OAuth and file sync.
type Service struct {
	cfg   *config.Config
	store *database.Store
	log   zerolog.Logger
}

func New(cfg *config.Config, store *database.Store, log zerolog.Logger) *Service {
	return &Service{cfg: cfg, store: store, log: log}
}

func (s *Service) oauthConfig() *oauth2.Config {
	return &oauth2.Config{
		ClientID:     s.cfg.Drive.ClientID,
		ClientSecret: s.cfg.Drive.ClientSecret,
		RedirectURL:  s.cfg.Drive.RedirectURL,
		Scopes:       driveScopes,
		Endpoint:     google.Endpoint,
	}
}

// AuthURL generates the Google OAuth URL with PKCE state.
func (s *Service) AuthURL(state string) string {
	return s.oauthConfig().AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.ApprovalForce)
}

// ExchangeCode exchanges the OAuth code for tokens and stores them.
func (s *Service) ExchangeCode(ctx context.Context, userID uuid.UUID, code string) error {
	cfg := s.oauthConfig()
	token, err := cfg.Exchange(ctx, code)
	if err != nil {
		return fmt.Errorf("exchange oauth code: %w", err)
	}

	accessEnc, err := s.encryptToken(token.AccessToken)
	if err != nil {
		return fmt.Errorf("encrypt access token: %w", err)
	}
	refreshEnc, err := s.encryptToken(token.RefreshToken)
	if err != nil {
		return fmt.Errorf("encrypt refresh token: %w", err)
	}

	conn := &models.DriveConnection{
		UserID:          userID,
		AccessTokenEnc:  accessEnc,
		RefreshTokenEnc: refreshEnc,
		TokenExpiry:     &token.Expiry,
	}
	return s.store.UpsertDriveConnection(ctx, conn)
}

// newDriveClient creates a Drive API client for a user using their stored tokens.
func (s *Service) newDriveClient(ctx context.Context, conn *models.DriveConnection) (*drive.Service, error) {
	accessToken, err := s.decryptToken(conn.AccessTokenEnc)
	if err != nil {
		return nil, fmt.Errorf("decrypt access token: %w", err)
	}
	refreshToken, err := s.decryptToken(conn.RefreshTokenEnc)
	if err != nil {
		return nil, fmt.Errorf("decrypt refresh token: %w", err)
	}

	token := &oauth2.Token{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		Expiry:       time.Now().Add(-1 * time.Second), // force refresh
	}
	if conn.TokenExpiry != nil {
		token.Expiry = *conn.TokenExpiry
	}

	tokenSource := s.oauthConfig().TokenSource(ctx, token)
	svc, err := drive.NewService(ctx, option.WithTokenSource(tokenSource))
	if err != nil {
		return nil, fmt.Errorf("create drive service: %w", err)
	}
	return svc, nil
}

// SyncableFile is a Drive file ready for processing.
type SyncableFile struct {
	ID       string
	Name     string
	MimeType string
	ModTime  time.Time
	Size     int64
}

// ListNewFiles returns Drive files that are new or modified since last sync.
func (s *Service) ListNewFiles(ctx context.Context, userID uuid.UUID) ([]SyncableFile, error) {
	conn, err := s.store.GetDriveConnection(ctx, userID)
	if err != nil || conn == nil {
		return nil, fmt.Errorf("no drive connection")
	}

	svc, err := s.newDriveClient(ctx, conn)
	if err != nil {
		return nil, err
	}

	supportedMIMEs := []string{
		"application/pdf",
		"application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		"text/plain",
		"text/csv",
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	}

	query := "trashed = false and ("
	for i, mime := range supportedMIMEs {
		if i > 0 {
			query += " or "
		}
		query += fmt.Sprintf("mimeType = '%s'", mime)
	}
	query += ")"

	var files []SyncableFile
	pageToken := ""
	for {
		call := svc.Files.List().
			Q(query).
			Fields("nextPageToken, files(id, name, mimeType, modifiedTime, size)").
			PageSize(100)
		if pageToken != "" {
			call = call.PageToken(pageToken)
		}
		resp, err := call.Context(ctx).Do()
		if err != nil {
			return nil, fmt.Errorf("list drive files: %w", err)
		}
		for _, f := range resp.Files {
			modTime, _ := time.Parse(time.RFC3339, f.ModifiedTime)
			files = append(files, SyncableFile{
				ID:       f.Id,
				Name:     f.Name,
				MimeType: f.MimeType,
				ModTime:  modTime,
				Size:     f.Size,
			})
		}
		if resp.NextPageToken == "" {
			break
		}
		pageToken = resp.NextPageToken
	}
	return files, nil
}

// DownloadFile downloads a Drive file to a local temp file and returns the path.
func (s *Service) DownloadFile(ctx context.Context, userID uuid.UUID, fileID string) (string, error) {
	conn, err := s.store.GetDriveConnection(ctx, userID)
	if err != nil || conn == nil {
		return "", fmt.Errorf("no drive connection")
	}
	svc, err := s.newDriveClient(ctx, conn)
	if err != nil {
		return "", err
	}

	resp, err := svc.Files.Get(fileID).Context(ctx).Download()
	if err != nil {
		return "", fmt.Errorf("download file %s: %w", fileID, err)
	}
	defer resp.Body.Close()

	tmpFile, err := os.CreateTemp("", "drive-*")
	if err != nil {
		return "", err
	}
	defer tmpFile.Close()

	if _, err := io.Copy(tmpFile, resp.Body); err != nil {
		return "", err
	}
	return tmpFile.Name(), nil
}

// encryptToken encrypts a token value using AES-GCM.
func (s *Service) encryptToken(plaintext string) (string, error) {
	key := s.tokenKey()
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	ciphertext := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

// decryptToken decrypts a stored token.
func (s *Service) decryptToken(ciphertext string) (string, error) {
	key := s.tokenKey()
	data, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(data) < gcm.NonceSize() {
		return "", fmt.Errorf("ciphertext too short")
	}
	nonce, cipherData := data[:gcm.NonceSize()], data[gcm.NonceSize():]
	plaintext, err := gcm.Open(nil, nonce, cipherData, nil)
	if err != nil {
		return "", err
	}
	return string(plaintext), nil
}

func (s *Service) tokenKey() []byte {
	k := []byte(s.cfg.Drive.TokenEncryptionKey)
	out := make([]byte, 32)
	copy(out, k)
	return out
}

// Status returns the current Drive connection status.
type Status struct {
	Connected  bool       `json:"connected"`
	LastSyncAt *time.Time `json:"last_sync_at,omitempty"`
	SyncStatus string     `json:"sync_status,omitempty"`
}

func (s *Service) GetStatus(ctx context.Context, userID uuid.UUID) (*Status, error) {
	conn, err := s.store.GetDriveConnection(ctx, userID)
	if err != nil {
		return nil, err
	}
	if conn == nil {
		return &Status{Connected: false}, nil
	}
	return &Status{
		Connected:  true,
		LastSyncAt: conn.LastSyncAt,
		SyncStatus: conn.SyncStatus,
	}, nil
}

// StateToken is a simple CSRF state for OAuth.
type StateToken struct {
	UserID    uuid.UUID `json:"user_id"`
	CreatedAt time.Time `json:"created_at"`
}

func EncodeState(userID uuid.UUID) string {
	b, _ := json.Marshal(StateToken{UserID: userID, CreatedAt: time.Now()})
	return base64.URLEncoding.EncodeToString(b)
}

func DecodeState(state string) (uuid.UUID, error) {
	b, err := base64.URLEncoding.DecodeString(state)
	if err != nil {
		return uuid.Nil, err
	}
	var t StateToken
	if err := json.Unmarshal(b, &t); err != nil {
		return uuid.Nil, err
	}
	if time.Since(t.CreatedAt) > 10*time.Minute {
		return uuid.Nil, fmt.Errorf("state token expired")
	}
	return t.UserID, nil
}
