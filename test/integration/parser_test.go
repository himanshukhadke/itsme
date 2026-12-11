package integration_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/personal-document-ai/internal/document/parser"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParser_TXT(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.txt")
	content := "My PAN number is ABCDE1234F.\nMy Aadhaar is 1234 5678 9012."
	require.NoError(t, os.WriteFile(path, []byte(content), 0600))

	p := parser.New()
	doc, err := p.Parse(context.Background(), path, "text/plain")
	require.NoError(t, err)
	require.Len(t, doc.Pages, 1)
	assert.Contains(t, doc.Pages[0].Content, "PAN")
	assert.Contains(t, doc.Pages[0].Content, "Aadhaar")
}

func TestParser_CSV(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "salary.csv")
	content := `Month,Salary,Employer
January,85000,Persistent Systems
February,85000,Persistent Systems
March,90000,Infosys
`
	require.NoError(t, os.WriteFile(path, []byte(content), 0600))

	p := parser.New()
	doc, err := p.Parse(context.Background(), path, "text/csv")
	require.NoError(t, err)
	require.Len(t, doc.Pages, 1)
	assert.Contains(t, doc.Pages[0].Content, "Persistent Systems")
	assert.Contains(t, doc.Pages[0].Content, "85000")
}

func TestParser_UnsupportedType(t *testing.T) {
	p := parser.New()
	_, err := p.Parse(context.Background(), "file.xyz", "application/xyz-unknown")
	assert.Error(t, err)
}

func TestParser_ExtensionFallback(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.csv")
	content := "a,b,c\n1,2,3\n"
	require.NoError(t, os.WriteFile(path, []byte(content), 0600))

	p := parser.New()
	// Pass wrong MIME type — should fall back to extension
	doc, err := p.Parse(context.Background(), path, "application/octet-stream")
	require.NoError(t, err)
	assert.NotEmpty(t, doc.Pages)
}
