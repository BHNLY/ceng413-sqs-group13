package tracker

import (
	"net/http"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// Limits for evidence files. They are enforced here, in the domain layer, so
// every storage backend and every caller gets the same rules.
const (
	MaxEvidenceBytes   = 2 << 20 // 2 MiB per file
	MaxEvidencePerTest = 20
	maxEvidenceName    = 120
)

// allowedEvidence maps the content type detected from the file bytes
// (never the type the client claims) to the file extension we store.
var allowedEvidence = map[string]string{
	"image/png":       ".png",
	"image/jpeg":      ".jpg",
	"image/gif":       ".gif",
	"application/pdf": ".pdf",
	"text/plain":      ".txt",
}

// Evidence is a file attached to one step of a test.
type Evidence struct {
	ID          int       `json:"id"`
	TestID      int       `json:"test_id"`
	Step        int       `json:"step"` // 0-based, like the step result API
	Name        string    `json:"name"`
	ContentType string    `json:"content_type"`
	Size        int       `json:"size"`
	At          time.Time `json:"at"`
}

// CheckEvidence validates a file and returns a safe display name and the
// detected content type. Anything that is not on the allow list is rejected.
func CheckEvidence(name string, data []byte) (safeName, contentType string, err error) {
	if len(data) == 0 || len(data) > MaxEvidenceBytes {
		return "", "", ErrInvalid
	}
	detected := http.DetectContentType(data)
	if i := strings.Index(detected, ";"); i >= 0 {
		detected = detected[:i]
	}
	ext, ok := allowedEvidence[detected]
	if !ok {
		return "", "", ErrInvalid
	}
	if detected == "text/plain" && !utf8.Valid(data) {
		return "", "", ErrInvalid
	}
	return cleanName(name, ext), detected, nil
}

// cleanName keeps only the base name, drops control characters and path
// separators, shortens it, and makes sure the extension matches the content.
func cleanName(name, ext string) string {
	name = filepath.Base(strings.ReplaceAll(name, `\`, "/"))
	var b strings.Builder
	for _, r := range name {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`/\:*?"<>|`, r) {
			continue
		}
		b.WriteRune(r)
	}
	base := strings.TrimSuffix(strings.TrimSpace(b.String()), filepath.Ext(b.String()))
	base = strings.Trim(base, ". ")
	if base == "" {
		base = "evidence"
	}
	if r := []rune(base); len(r) > maxEvidenceName {
		base = string(r[:maxEvidenceName])
	}
	return base + ext
}
