//go:build dgmdebug

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The debug bridge lets a developer (or their coding agent) look inside a
// local build: run JavaScript in the app's page and read its console. It
// listens only on the app's own socket, which only this user can open.

const EventDebugEval = "debug:eval"

func init() {
	application.RegisterEvent[DebugEval](EventDebugEval)
	b := &DebugService{waiting: map[string]chan DebugResult{}}
	debugServices = append(debugServices, application.NewService(b))
	debugRoutes = b.routes
}

type DebugEval struct {
	ID   string `json:"id"`
	Code string `json:"code"`
}

type DebugResult struct {
	Value string `json:"value"`
	Error string `json:"error,omitempty"`
}

type logLine struct {
	Seq   int    `json:"seq"`
	Time  string `json:"time"`
	Level string `json:"level"`
	Text  string `json:"text"`
}

type DebugService struct {
	mu      sync.Mutex
	seq     int
	waiting map[string]chan DebugResult
	logs    []logLine
}

// Enabled tells the page that this build has the debug bridge.
func (b *DebugService) Enabled() bool { return true }

// Result is called by the page with the outcome of an eval.
func (b *DebugService) Result(id string, value, errText string) {
	b.mu.Lock()
	ch := b.waiting[id]
	delete(b.waiting, id)
	b.mu.Unlock()
	if ch != nil {
		ch <- DebugResult{Value: value, Error: errText}
	}
}

// Log is called by the page for each console message and error.
func (b *DebugService) Log(level, text string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.seq++
	b.logs = append(b.logs, logLine{Seq: b.seq, Time: time.Now().Format("15:04:05.000"), Level: level, Text: text})
	if len(b.logs) > 2000 {
		b.logs = b.logs[len(b.logs)-2000:]
	}
}

func (b *DebugService) routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /debug/eval", b.handleEval)
	mux.HandleFunc("GET /debug/logs", b.handleLogs)
}

func (b *DebugService) handleEval(w http.ResponseWriter, req *http.Request) {
	code, err := io.ReadAll(io.LimitReader(req.Body, 1<<20))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	app := application.Get()
	if app == nil {
		http.Error(w, "app not running", http.StatusServiceUnavailable)
		return
	}
	secs, _ := strconv.Atoi(req.URL.Query().Get("timeout"))
	if secs <= 0 || secs > 120 {
		secs = 20
	}
	b.mu.Lock()
	b.seq++
	id := fmt.Sprintf("e%d", b.seq)
	ch := make(chan DebugResult, 1)
	b.waiting[id] = ch
	b.mu.Unlock()
	app.Event.Emit(EventDebugEval, DebugEval{ID: id, Code: string(code)})
	select {
	case r := <-ch:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(r)
	case <-time.After(time.Duration(secs) * time.Second):
		b.mu.Lock()
		delete(b.waiting, id)
		b.mu.Unlock()
		http.Error(w, "the page didn't answer in time", http.StatusGatewayTimeout)
	case <-req.Context().Done():
	}
}

func (b *DebugService) handleLogs(w http.ResponseWriter, req *http.Request) {
	since, _ := strconv.Atoi(req.URL.Query().Get("since"))
	b.mu.Lock()
	var out []logLine
	for _, l := range b.logs {
		if l.Seq > since {
			out = append(out, l)
		}
	}
	b.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}
