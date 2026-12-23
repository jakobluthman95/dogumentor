package review

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestInboxDeliver(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "dgm-inbox-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	sock := filepath.Join(dir, "s.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	lines := make(chan []string, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		var got []string
		sc := bufio.NewScanner(c)
		for sc.Scan() {
			got = append(got, sc.Text())
		}
		lines <- got
	}()

	if err := InboxDeliver(Inbox{Socket: sock, Token: "tok"}, "hello\nthere"); err != nil {
		t.Fatal(err)
	}
	got := <-lines
	if len(got) != 2 {
		t.Fatalf("want auth + message lines, got %q", got)
	}
	var auth map[string]string
	_ = json.Unmarshal([]byte(got[0]), &auth)
	if auth["type"] != "auth" || auth["token"] != "tok" {
		t.Fatalf("auth line %q", got[0])
	}
	var msg struct {
		Type    string `json:"type"`
		Message struct {
			Role, Content string
		} `json:"message"`
	}
	_ = json.Unmarshal([]byte(got[1]), &msg)
	if msg.Type != "user" || msg.Message.Role != "user" || msg.Message.Content != "hello\nthere" {
		t.Fatalf("message line %q", got[1])
	}
}

func TestInboxDeliverWithoutSession(t *testing.T) {
	err := InboxDeliver(Inbox{Socket: filepath.Join(t.TempDir(), "gone.sock")}, "x")
	if err == nil || !strings.Contains(err.Error(), "isn't running") {
		t.Fatalf("got %v", err)
	}
}

func TestRecordInboxDropsDeadSockets(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := RecordInbox("dead", filepath.Join(t.TempDir(), "x.sock"), "t", time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, ok := InboxFor("dead"); ok {
		t.Fatal("a missing socket should not count as a live inbox")
	}
	info, err := os.Stat(inboxFile())
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("inbox file should be private: %v %v", info, err)
	}
}

func TestWatchReturnsWhenReviewArrives(t *testing.T) {
	dir := t.TempDir()
	r := &Review{ID: "abc123", Kind: Doc, Rel: "a.md", Origin: FromApp, Decision: Changes, Target: TargetSession + "s1", Note: "fix it"}
	go func() {
		time.Sleep(50 * time.Millisecond)
		_ = Save(dir, r)
	}()
	var out bytes.Buffer
	done := make(chan error, 1)
	go func() { done <- watchCmd(dir, "s1", 10*time.Millisecond, &out) }()
	select {
	case err := <-done:
		if err != nil || !strings.Contains(out.String(), "fix it") {
			t.Fatalf("err %v, out %q", err, out.String())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("watch didn't return")
	}
}
