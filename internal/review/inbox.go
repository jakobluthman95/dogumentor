package review

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/setup"
)

// Inbox is a running agent session's message socket (see agents.InboxEnv).
// A message posted there starts a turn when the session is idle.
type Inbox struct {
	Socket string    `json:"socket"`
	Token  string    `json:"token,omitempty"`
	Seen   time.Time `json:"seen"`
}

var inboxMu sync.Mutex

func inboxFile() string { return filepath.Join(setup.ConfigDir(), "inbox.json") }

func loadInboxes() map[string]Inbox {
	out := map[string]Inbox{}
	b, err := os.ReadFile(inboxFile())
	if err == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out
}

func saveInboxes(m map[string]Inbox) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(inboxFile()), 0o700); err != nil {
		return err
	}
	tmp := inboxFile() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, inboxFile())
}

// RecordInbox remembers the messaging socket of a session, read from the
// hook's environment. Sessions whose socket is gone are dropped.
func RecordInbox(sessionID, socket, token string, now time.Time) error {
	if sessionID == "" || socket == "" {
		return nil
	}
	inboxMu.Lock()
	defer inboxMu.Unlock()
	m := loadInboxes()
	m[sessionID] = Inbox{Socket: socket, Token: token, Seen: now}
	for id, in := range m {
		if _, err := os.Stat(in.Socket); err != nil {
			delete(m, id)
		}
	}
	return saveInboxes(m)
}

// InboxFor returns a session's messaging socket while it still exists.
func InboxFor(sessionID string) (Inbox, bool) {
	inboxMu.Lock()
	defer inboxMu.Unlock()
	in, ok := loadInboxes()[sessionID]
	if !ok {
		return Inbox{}, false
	}
	if info, err := os.Stat(in.Socket); err != nil || info.Mode()&os.ModeSocket == 0 {
		return Inbox{}, false
	}
	return in, true
}

// ErrNoInbox means the session isn't running, or never told us its socket.
var ErrNoInbox = errors.New("the session isn't running")

// InboxDeliver posts text to a session as a user message.
func InboxDeliver(in Inbox, text string) error {
	conn, err := net.DialTimeout("unix", in.Socket, 3*time.Second)
	if err != nil {
		return fmt.Errorf("%w (%v)", ErrNoInbox, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	w := bufio.NewWriter(conn)
	enc := json.NewEncoder(w)
	if in.Token != "" {
		if err := enc.Encode(map[string]string{"type": "auth", "token": in.Token}); err != nil {
			return err
		}
	}
	msg := map[string]any{"type": "user", "message": map[string]string{"role": "user", "content": text}}
	if err := enc.Encode(msg); err != nil {
		return err
	}
	if err := w.Flush(); err != nil {
		return err
	}
	if uc, ok := conn.(*net.UnixConn); ok {
		_ = uc.CloseWrite()
	}
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	reply, _ := bufio.NewReader(conn).ReadString('\n')
	return inboxReplyError(reply)
}

func inboxReplyError(reply string) error {
	var r struct {
		Type  string `json:"type"`
		Error string `json:"error"`
		OK    *bool  `json:"ok"`
	}
	if json.Unmarshal([]byte(reply), &r) != nil {
		return nil
	}
	if r.Error != "" {
		return errors.New(r.Error)
	}
	if r.OK != nil && !*r.OK {
		return errors.New("the session refused the message")
	}
	return nil
}
