package review

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// Limits for images attached to comments.
const (
	MaxImageBytes       = 5 << 20
	MaxImagesPerComment = 5
)

var imageTypes = map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp"}

// Attachment is an image added to a comment.
type Attachment struct {
	Name string `json:"name"`
	File string `json:"file"`
	Type string `json:"type"`
	Size int    `json:"size"`
	// Path is the absolute path, for agents that read files.
	Path string `json:"path"`
}

func attachmentsDir(docsDir, reviewID string) string {
	return filepath.Join(Dir(docsDir), reviewID, "attachments")
}

// SaveAttachment stores an image for a review's comment.
func SaveAttachment(docsDir, reviewID, name string, data []byte) (Attachment, error) {
	if !validID(reviewID) {
		return Attachment{}, fmt.Errorf("invalid review id %q", reviewID)
	}
	if len(data) > MaxImageBytes {
		return Attachment{}, fmt.Errorf("%s is larger than 5 MB", name)
	}
	typ := http.DetectContentType(data)
	ext, ok := imageTypes[typ]
	if !ok {
		return Attachment{}, fmt.Errorf("%s isn't a PNG, JPEG, GIF or WebP image", name)
	}
	var rb [6]byte
	_, _ = rand.Read(rb[:])
	file := hex.EncodeToString(rb[:]) + ext
	dir := attachmentsDir(docsDir, reviewID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Attachment{}, err
	}
	p := filepath.Join(dir, file)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		return Attachment{}, err
	}
	name = filepath.Base(strings.TrimSpace(name))
	if name == "" || name == "." {
		name = "image" + ext
	}
	return Attachment{Name: name, File: file, Type: typ, Size: len(data), Path: p}, nil
}

// ReadAttachment returns an attached image's bytes.
func ReadAttachment(docsDir, reviewID, file string) ([]byte, string, error) {
	if !validID(reviewID) || file != filepath.Base(file) || strings.HasPrefix(file, ".") {
		return nil, "", fmt.Errorf("invalid attachment %q", file)
	}
	b, err := os.ReadFile(filepath.Join(attachmentsDir(docsDir, reviewID), file))
	if err != nil {
		return nil, "", err
	}
	return b, http.DetectContentType(b), nil
}

// PruneAttachments removes images no comment of r refers to any more.
func PruneAttachments(docsDir string, r *Review) {
	used := map[string]bool{}
	for _, c := range r.Comments {
		for _, a := range c.Attachments {
			used[a.File] = true
		}
	}
	entries, err := os.ReadDir(attachmentsDir(docsDir, r.ID))
	if err != nil {
		return
	}
	for _, e := range entries {
		if !used[e.Name()] {
			_ = os.Remove(filepath.Join(attachmentsDir(docsDir, r.ID), e.Name()))
		}
	}
}

// Images lists every image attached to a review's comments.
func Images(r *Review) []Attachment {
	var out []Attachment
	for _, c := range r.Comments {
		out = append(out, c.Attachments...)
	}
	return out
}
