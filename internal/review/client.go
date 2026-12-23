package review

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"time"
)

// BundleID is the desktop app's macOS bundle identifier.
const BundleID = "com.github.jakobluthman95.dogumentor"

func socketClient(docsDir string, timeout time.Duration) *http.Client {
	sock := SocketPath(docsDir)
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, "unix", sock)
			},
		},
	}
}

// Running reports whether the desktop app is listening.
func Running(docsDir string) bool {
	resp, err := socketClient(docsDir, 2*time.Second).Get("http://dogumentor/ping")
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// EnsureApp starts the desktop app when it isn't running and waits for it.
// DGM_DESKTOP_APP names the app (.app bundle or binary) to start; without it
// the app is found by its bundle identifier.
func EnsureApp(docsDir string) error {
	if Running(docsDir) {
		return nil
	}
	var cmd *exec.Cmd
	if app := os.Getenv("DGM_DESKTOP_APP"); app != "" {
		if fi, err := os.Stat(app); err == nil && fi.IsDir() {
			cmd = exec.Command("open", "-g", app)
		} else {
			cmd = exec.Command(app)
		}
	} else {
		cmd = exec.Command("open", "-g", "-b", BundleID)
	}
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("starting the Dogumentor desktop app: %w", err)
	}
	go cmd.Wait()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(300 * time.Millisecond)
		if Running(docsDir) {
			return nil
		}
	}
	return errors.New("the Dogumentor desktop app did not start (build it with make desktop, or set DGM_DESKTOP_APP)")
}

// Request hands a review to the app and blocks until the user decides.
func Request(docsDir string, r *Review) (*Review, error) {
	if err := EnsureApp(docsDir); err != nil {
		return nil, err
	}
	body, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	resp, err := socketClient(docsDir, 0).Post("http://dogumentor/reviews", "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("talking to the Dogumentor desktop app: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("Dogumentor desktop app: %s", bytes.TrimSpace(msg))
	}
	var out Review
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return &out, nil
}

// AgentInfo describes a running Dogumentor MCP server, as shown in the app.
type AgentInfo struct {
	ID     string `json:"id"`
	Client string `json:"client"`
	Cwd    string `json:"cwd"`
}

// Submit hands a review to the app and returns at once with its ID.
func Submit(docsDir string, r *Review) (*Review, error) {
	if err := EnsureApp(docsDir); err != nil {
		return nil, err
	}
	body, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	resp, err := socketClient(docsDir, 10*time.Second).Post("http://dogumentor/reviews?async=1", "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("talking to the Dogumentor desktop app: %w", err)
	}
	return decodeReview(resp)
}

// Wait returns a review once it is decided, or as it is after timeout.
func Wait(docsDir, id string, timeout time.Duration) (*Review, error) {
	if !validID(id) {
		return nil, fmt.Errorf("invalid review id %q", id)
	}
	url := fmt.Sprintf("http://dogumentor/reviews/%s/wait?timeout=%d", id, int(timeout.Seconds()))
	resp, err := socketClient(docsDir, timeout+10*time.Second).Get(url)
	if err != nil {
		if r, lerr := Load(docsDir, id); lerr == nil && r.Decision != Open {
			return r, nil
		}
		return nil, fmt.Errorf("talking to the Dogumentor desktop app: %w", err)
	}
	return decodeReview(resp)
}

func decodeReview(resp *http.Response) (*Review, error) {
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("Dogumentor desktop app: %s", bytes.TrimSpace(msg))
	}
	var out Review
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Attach keeps the agent registered with the app until ctx ends, so the
// app lists it as connected. It reconnects every 10 seconds, or at once on
// wake, and never starts the app itself. connected reports each change.
func Attach(ctx context.Context, docsDir string, info AgentInfo, wake <-chan struct{}, connected func(bool)) {
	body, _ := json.Marshal(info)
	client := socketClient(docsDir, 0)
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://dogumentor/agents", bytes.NewReader(body))
		if err == nil {
			if resp, err := client.Do(req); err == nil {
				if resp.StatusCode == http.StatusOK {
					connected(true)
				}
				_, _ = io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
				connected(false)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-wake:
		case <-time.After(10 * time.Second):
		}
	}
}

// Call posts in as JSON to path on the app's socket and decodes the reply
// into out, starting the app first when it isn't running.
func Call(docsDir, path string, in, out any, timeout time.Duration) error {
	if err := EnsureApp(docsDir); err != nil {
		return err
	}
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	resp, err := socketClient(docsDir, timeout).Post("http://dogumentor"+path, "application/json", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("talking to the Dogumentor desktop app: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("Dogumentor desktop app: %s", bytes.TrimSpace(msg))
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// OpenRequest asks the app to show a doc or a board.
type OpenRequest struct {
	Kind string `json:"kind"`
	Ref  string `json:"ref"`
}

const (
	OpenDoc   = "doc"
	OpenBoard = "board"
)

// OpenInApp shows a doc or a board in the desktop app and brings its window to
// the front, starting the app first when it isn't running.
func OpenInApp(docsDir, kind, ref string) error {
	var out struct{}
	return Call(docsDir, "/open", OpenRequest{Kind: kind, Ref: ref}, &out, 10*time.Second)
}
