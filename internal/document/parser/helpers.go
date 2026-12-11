package parser

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

// extractDOCXZip reads the DOCX (zip) content and returns plain text.
func extractDOCXZip(data []byte) (string, error) {
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", fmt.Errorf("open docx zip: %w", err)
	}

	for _, f := range r.File {
		if f.Name != "word/document.xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		defer rc.Close()

		return xmlToText(rc)
	}
	return "", fmt.Errorf("word/document.xml not found in docx")
}

// xmlToText strips XML tags and returns whitespace-normalized text.
func xmlToText(r interface{ Read([]byte) (int, error) }) (string, error) {
	var sb strings.Builder
	decoder := xml.NewDecoder(r.(interface {
		Read([]byte) (int, error)
	}))

	inBody := false
	for {
		tok, err := decoder.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			local := t.Name.Local
			if local == "body" {
				inBody = true
			}
			if local == "br" || local == "p" || local == "tr" {
				sb.WriteRune('\n')
			}
		case xml.CharData:
			if inBody {
				sb.Write(t)
			}
		}
	}
	return cleanText(sb.String()), nil
}

// xlsxToText extracts text from an XLSX file using a minimal ZIP/XML approach.
func xlsxToText(filePath string) (string, error) {
	r, err := zip.OpenReader(filePath)
	if err != nil {
		return "", fmt.Errorf("open xlsx: %w", err)
	}
	defer r.Close()

	// First collect shared strings
	var sharedStrings []string
	for _, f := range r.File {
		if f.Name == "xl/sharedStrings.xml" {
			rc, err := f.Open()
			if err != nil {
				break
			}
			defer rc.Close()
			sharedStrings = parseSharedStrings(rc)
			break
		}
	}

	var sb strings.Builder
	for _, f := range r.File {
		if !strings.HasPrefix(f.Name, "xl/worksheets/sheet") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}

		sheetName := filepath.Base(f.Name)
		sb.WriteString(fmt.Sprintf("\n=== Sheet: %s ===\n", sheetName))
		sb.WriteString(parseSheetXML(rc, sharedStrings))
		rc.Close()
	}
	return sb.String(), nil
}

func parseSharedStrings(r interface{ Read([]byte) (int, error) }) []string {
	var result []string
	decoder := xml.NewDecoder(r)
	var current strings.Builder
	inT := false
	for {
		tok, err := decoder.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "t" {
				inT = true
				current.Reset()
			} else if t.Name.Local == "si" {
				current.Reset()
			}
		case xml.EndElement:
			if t.Name.Local == "t" {
				inT = false
			} else if t.Name.Local == "si" {
				result = append(result, current.String())
			}
		case xml.CharData:
			if inT {
				current.Write(t)
			}
		}
	}
	return result
}

func parseSheetXML(r interface{ Read([]byte) (int, error) }, shared []string) string {
	var sb strings.Builder
	decoder := xml.NewDecoder(r)
	var rowVals []string
	inV := false
	currentType := ""
	var cellVal strings.Builder

	for {
		tok, err := decoder.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "row":
				rowVals = nil
			case "c":
				currentType = ""
				for _, a := range t.Attr {
					if a.Name.Local == "t" {
						currentType = a.Value
					}
				}
				cellVal.Reset()
			case "v":
				inV = true
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "v":
				inV = false
				val := cellVal.String()
				if currentType == "s" {
					idx := 0
					fmt.Sscanf(val, "%d", &idx)
					if idx < len(shared) {
						val = shared[idx]
					}
				}
				rowVals = append(rowVals, val)
			case "row":
				sb.WriteString(strings.Join(rowVals, " | "))
				sb.WriteRune('\n')
			}
		case xml.CharData:
			if inV {
				cellVal.Write(t)
			}
		}
	}
	return sb.String()
}

func runCommand(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	return cmd.Run()
}

func commandExists(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}
