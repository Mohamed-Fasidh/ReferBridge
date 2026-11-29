package main

import (
	"archive/zip"
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestResumeDOCXGeneratedByPythonDocx(t *testing.T) {
	data, err := os.ReadFile("testdata/synthetic-resume.docx")
	if err != nil {
		t.Fatal(err)
	}
	media, err := validateResume(data)
	if err != nil || media != "application/vnd.openxmlformats-officedocument.wordprocessingml.document" {
		t.Fatalf("generated DOCX rejected: %v", err)
	}
}

func syntheticDOCX(t *testing.T, names ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, name := range names {
		f, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		content := "synthetic"
		switch name {
		case "[Content_Types].xml":
			content = `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`
		case "word/document.xml":
			content = `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body/></w:document>`
		}
		if _, err = f.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestDOCXPartXMLValidation(t *testing.T) {
	for _, tc := range []struct {
		data        string
		types, want bool
	}{
		{`<document xmlns="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><body/></document>`, false, true},
		{`<document xmlns="http://purl.oclc.org/ooxml/wordprocessingml/main"><body/></document>`, false, true},
		{`<document xmlns="http://schemas.openxmlformats.org/wordprocessingml/2006/main">`, false, false},
		{`<document xmlns="wrong"/>`, false, false},
		{`<!DOCTYPE x><document xmlns="http://schemas.openxmlformats.org/wordprocessingml/2006/main"/>`, false, false},
		{`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`, true, true},
		{`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/word/document.xml" ContentType="application/vnd.ms-word.document.macroEnabled.main+xml"/></Types>`, true, false},
		{`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`, true, false},
	} {
		if got := validDOCXXML([]byte(tc.data), tc.types); got != tc.want {
			t.Fatalf("XML validation got %v want %v", got, tc.want)
		}
	}
}

func TestDOCXRejectsInvalidXMLParts(t *testing.T) {
	for _, tc := range []struct{ types, document string }{
		{`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`, `not XML`},
		{`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`, `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"/>`},
	} {
		var buf bytes.Buffer
		z := zip.NewWriter(&buf)
		for _, part := range []struct{ name, body string }{{"[Content_Types].xml", tc.types}, {"word/document.xml", tc.document}} {
			w, err := z.Create(part.name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = w.Write([]byte(part.body)); err != nil {
				t.Fatal(err)
			}
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := validateResume(buf.Bytes()); err == nil {
			t.Fatal("invalid DOCX XML accepted")
		}
	}
}

func TestResumeValidation(t *testing.T) {
	goodDOCX := syntheticDOCX(t, "[Content_Types].xml", "word/document.xml")
	for _, tc := range []struct {
		name string
		data []byte
		want string
	}{
		{"pdf", []byte("%PDF-1.7\nsynthetic\n%%EOF\n"), "application/pdf"},
		{"docx", goodDOCX, "application/vnd.openxmlformats-officedocument.wordprocessingml.document"},
		{"empty", nil, ""}, {"too large", bytes.Repeat([]byte("a"), maxResumeBytes+1), ""},
		{"invalid pdf", []byte("%PDF-1.7\nmissing end"), ""},
		{"unrelated zip", syntheticDOCX(t, "picture.png"), ""},
		{"traversal", syntheticDOCX(t, "[Content_Types].xml", "word/document.xml", "../outside"), ""},
		{"duplicate", syntheticDOCX(t, "[Content_Types].xml", "word/document.xml", "word/document.xml"), ""},
		{"macro", syntheticDOCX(t, "[Content_Types].xml", "word/document.xml", "word/vbaProject.bin"), ""},
		{"truncated", goodDOCX[:len(goodDOCX)-10], ""},
		{"backslash", syntheticDOCX(t, "[Content_Types].xml", "word/document.xml", strings.Join([]string{"word", "x"}, `\`)), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := validateResume(tc.data)
			if got != tc.want || (tc.want == "") != (err != nil) {
				t.Fatalf("got %q, error %v", got, err)
			}
		})
	}
}
