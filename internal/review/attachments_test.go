package review

import (
	"os"
	"strings"
	"testing"
)

var pngBytes = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89")

func TestAttachments(t *testing.T) {
	dir := t.TempDir()
	r := &Review{ID: NewID(), Kind: Plan, Decision: Changes}
	if _, err := SaveAttachment(dir, r.ID, "notes.txt", []byte("hello")); err == nil {
		t.Fatal("only images are accepted")
	}
	if _, err := SaveAttachment(dir, r.ID, "big.png", append(pngBytes, make([]byte, MaxImageBytes)...)); err == nil {
		t.Fatal("images over 5 MB are refused")
	}
	a, err := SaveAttachment(dir, r.ID, "shot.png", pngBytes)
	if err != nil || a.Type != "image/png" {
		t.Fatalf("%+v %v", a, err)
	}
	b, err := SaveAttachment(dir, r.ID, "other.png", pngBytes)
	if err != nil {
		t.Fatal(err)
	}
	r.Comments = []Comment{{ID: "1", Quote: "q", Body: "see image", Attachments: []Attachment{a}}}
	if err := Save(dir, r); err != nil {
		t.Fatal(err)
	}
	if fb := Feedback(r); !strings.Contains(fb, a.Path) || !strings.Contains(fb, "shot.png") {
		t.Fatalf("feedback should list the image path:\n%s", fb)
	}
	PruneAttachments(dir, r)
	if _, err := os.Stat(b.Path); !os.IsNotExist(err) {
		t.Fatal("unused images are removed")
	}
	if _, _, err := ReadAttachment(dir, r.ID, a.File); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ReadAttachment(dir, r.ID, "../"+r.ID+".json"); err == nil {
		t.Fatal("paths outside the attachments folder are refused")
	}
	if err := Delete(dir, r.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(a.Path); !os.IsNotExist(err) {
		t.Fatal("deleting a review removes its images")
	}
}
