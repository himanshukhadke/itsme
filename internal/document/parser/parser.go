package parser

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ledongthuc/pdf"
	"github.com/personal-document-ai/internal/models"
)

// Parser extracts text from documents.
type Parser struct{}

func New() *Parser { return &Parser{} }

// Parse dispatches to the appropriate parser based on MIME type.
func (p *Parser) Parse(ctx context.Context, filePath, mimeType string) (*models.ParsedDocument, error) {
	switch mimeType {
	case "application/pdf":
		return p.parsePDF(ctx, filePath)
	case "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		"application/msword":
		return p.parseDOCX(ctx, filePath)
	case "text/plain":
		return p.parseTXT(ctx, filePath)
	case "text/csv", "application/csv":
		return p.parseCSV(ctx, filePath)
	case "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		"application/vnd.ms-excel":
		return p.parseXLSX(ctx, filePath)
	default:
		ext := strings.ToLower(filepath.Ext(filePath))
		switch ext {
		case ".pdf":
			return p.parsePDF(ctx, filePath)
		case ".docx":
			return p.parseDOCX(ctx, filePath)
		case ".txt":
			return p.parseTXT(ctx, filePath)
		case ".csv":
			return p.parseCSV(ctx, filePath)
		case ".xlsx":
			return p.parseXLSX(ctx, filePath)
		}
		return nil, fmt.Errorf("unsupported file type: %s", mimeType)
	}
}

func (p *Parser) parsePDF(ctx context.Context, filePath string) (*models.ParsedDocument, error) {
	f, r, err := pdf.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("open pdf: %w", err)
	}
	defer f.Close()

	numPages := r.NumPage()
	doc := &models.ParsedDocument{
		Pages:    make([]models.ParsedPage, 0, numPages),
		Metadata: map[string]string{"source": filePath},
	}

	for i := 1; i <= numPages; i++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		page := r.Page(i)
		if page.V.IsNull() {
			continue
		}
		text, err := page.GetPlainText(nil)
		if err != nil || strings.TrimSpace(text) == "" {
			// Try OCR fallback
			text = p.ocrPage(filePath, i)
		}
		text = cleanText(text)
		if text != "" {
			doc.Pages = append(doc.Pages, models.ParsedPage{
				Number:  i,
				Content: text,
			})
		}
	}

	if len(doc.Pages) == 0 {
		return nil, fmt.Errorf("no text extracted from PDF (try enabling OCR with tesseract+pdftoppm)")
	}
	return doc, nil
}

// ocrPage calls tesseract for a single PDF page (requires tesseract & pdftoppm installed).
func (p *Parser) ocrPage(pdfPath string, pageNum int) string {
	tmpDir, err := os.MkdirTemp("", "ocr-*")
	if err != nil {
		return ""
	}
	defer os.RemoveAll(tmpDir)

	imgPrefix := filepath.Join(tmpDir, "page")
	err = runCommand("pdftoppm",
		"-f", fmt.Sprintf("%d", pageNum),
		"-l", fmt.Sprintf("%d", pageNum),
		"-r", "300",
		pdfPath, imgPrefix)
	if err != nil {
		return ""
	}

	entries, _ := os.ReadDir(tmpDir)
	for _, e := range entries {
		if !e.IsDir() {
			imgPath := filepath.Join(tmpDir, e.Name())
			ocrOut := imgPath + "_ocr"
			if err := runCommand("tesseract", imgPath, ocrOut, "-l", "eng"); err != nil {
				continue
			}
			txtPath := ocrOut + ".txt"
			data, err := os.ReadFile(txtPath)
			if err == nil && len(data) > 0 {
				return cleanText(string(data))
			}
		}
	}
	return ""
}

func (p *Parser) parseDOCX(_ context.Context, filePath string) (*models.ParsedDocument, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("read docx: %w", err)
	}
	text, err := extractDOCXZip(data)
	if err != nil {
		return nil, fmt.Errorf("extract docx text: %w", err)
	}
	return singlePageDoc(text, filePath), nil
}

func (p *Parser) parseTXT(_ context.Context, filePath string) (*models.ParsedDocument, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	return singlePageDoc(cleanText(string(data)), filePath), nil
}

func (p *Parser) parseCSV(_ context.Context, filePath string) (*models.ParsedDocument, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	text := csvToText(string(data))
	return singlePageDoc(text, filePath), nil
}

func (p *Parser) parseXLSX(_ context.Context, filePath string) (*models.ParsedDocument, error) {
	text, err := xlsxToText(filePath)
	if err != nil {
		return nil, err
	}
	return singlePageDoc(text, filePath), nil
}

func singlePageDoc(text, path string) *models.ParsedDocument {
	return &models.ParsedDocument{
		Pages:    []models.ParsedPage{{Number: 1, Content: text}},
		Metadata: map[string]string{"source": path},
	}
}

func cleanText(s string) string {
	var buf bytes.Buffer
	prevSpace := false
	for _, r := range s {
		switch {
		case r == '\n' || r == '\r':
			if !prevSpace {
				buf.WriteRune('\n')
				prevSpace = true
			}
		case r == '\t' || r == ' ':
			if !prevSpace {
				buf.WriteRune(' ')
				prevSpace = true
			}
		default:
			buf.WriteRune(r)
			prevSpace = false
		}
	}
	return strings.TrimSpace(buf.String())
}

func csvToText(data string) string {
	lines := strings.Split(data, "\n")
	var sb strings.Builder
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		fields := strings.Split(line, ",")
		for i, f := range fields {
			fields[i] = strings.Trim(strings.TrimSpace(f), `"`)
		}
		sb.WriteString(strings.Join(fields, " | "))
		sb.WriteRune('\n')
	}
	return sb.String()
}

// IsOCRAvailable returns true if tesseract and pdftoppm are on PATH.
func IsOCRAvailable() bool {
	return commandExists("tesseract") && commandExists("pdftoppm")
}

// ReadContent reads a file into bytes (helper for tests).
func ReadContent(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}
