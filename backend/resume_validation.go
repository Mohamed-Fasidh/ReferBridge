package main

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"io/fs"
	"path"
	"strings"
)

// Validation is only one part of safe upload handling. Callers must also
// enforce authorization, scan content, and store files privately.
const maxResumeBytes = 5 << 20
const maxResumeExpandedBytes = 20 << 20

const docxContentTypesNS = "http://schemas.openxmlformats.org/package/2006/content-types"
const docxMainType = "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"

// Validate the two required XML parts as well-formed documents with the
// expected roots, and require an ordinary DOCX main-document content type.
func validDOCXXML(data []byte, contentTypes bool) bool {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	depth, roots := 0, 0
	mainType := false
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return roots == 1 && depth == 0 && (!contentTypes || mainType)
		}
		if err != nil {
			return false
		}
		switch v := token.(type) {
		case xml.Directive:
			return false
		case xml.CharData:
			if depth == 0 && strings.TrimSpace(string(v)) != "" {
				return false
			}
		case xml.StartElement:
			if depth == 0 {
				roots++
				if roots != 1 {
					return false
				}
				if contentTypes {
					if v.Name.Space != docxContentTypesNS || v.Name.Local != "Types" {
						return false
					}
				} else if v.Name.Local != "document" || (v.Name.Space != "http://schemas.openxmlformats.org/wordprocessingml/2006/main" && v.Name.Space != "http://purl.oclc.org/ooxml/wordprocessingml/main") {
					return false
				}
			} else if contentTypes && depth == 1 && v.Name.Space == docxContentTypesNS && v.Name.Local == "Override" {
				var part, kind string
				for _, attr := range v.Attr {
					if attr.Name.Space == "" && attr.Name.Local == "PartName" {
						part = attr.Value
					}
					if attr.Name.Space == "" && attr.Name.Local == "ContentType" {
						kind = attr.Value
					}
				}
				if part == "/word/document.xml" {
					if mainType || kind != docxMainType {
						return false
					}
					mainType = true
				}
			}
			depth++
		case xml.EndElement:
			depth--
			if depth < 0 {
				return false
			}
		}
	}
}

func validateResume(data []byte) (string, error) {
	invalid := errors.New("resume must be a valid PDF or DOCX no larger than 5 MiB")
	if len(data) == 0 || len(data) > maxResumeBytes {
		return "", invalid
	}
	if bytes.HasPrefix(data, []byte("%PDF-")) {
		start := len(data) - 1024
		if start < 0 {
			start = 0
		}
		if !bytes.Contains(data[start:], []byte("%%EOF")) {
			return "", invalid
		}
		return "application/pdf", nil
	}
	if !bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		return "", invalid
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(z.File) == 0 || len(z.File) > 1000 {
		return "", invalid
	}
	var expanded uint64
	contentTypes, document := false, false
	seen := make(map[string]bool, len(z.File))
	for _, f := range z.File {
		name := f.Name
		clean := path.Clean(name)
		if name == "" || strings.Contains(name, `\`) || strings.HasPrefix(name, "/") || clean == ".." || strings.HasPrefix(clean, "../") || clean != strings.TrimSuffix(name, "/") || f.Mode()&(fs.ModeType&^fs.ModeDir) != 0 {
			return "", invalid
		}
		if seen[name] {
			return "", invalid
		}
		seen[name] = true
		if f.UncompressedSize64 > maxResumeExpandedBytes || expanded > maxResumeExpandedBytes-f.UncompressedSize64 {
			return "", invalid
		}
		expanded += f.UncompressedSize64
		entry, err := f.Open()
		if err != nil {
			return "", invalid
		}
		var content bytes.Buffer
		var target io.Writer = io.Discard
		if name == "[Content_Types].xml" || name == "word/document.xml" {
			target = &content
		}
		n, readErr := io.Copy(target, io.LimitReader(entry, int64(f.UncompressedSize64)+1))
		closeErr := entry.Close()
		if readErr != nil || closeErr != nil || n != int64(f.UncompressedSize64) {
			return "", invalid
		}
		switch name {
		case "[Content_Types].xml":
			contentTypes = validDOCXXML(content.Bytes(), true)
		case "word/document.xml":
			document = validDOCXXML(content.Bytes(), false)
		}
		if strings.HasSuffix(strings.ToLower(name), "vbaproject.bin") {
			return "", invalid
		}
	}
	if !contentTypes || !document {
		return "", invalid
	}
	return "application/vnd.openxmlformats-officedocument.wordprocessingml.document", nil
}
