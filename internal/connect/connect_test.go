package connect

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakobluthman95/dogumentor/internal/review"
)

func opts(t *testing.T) Options {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	bin := filepath.Join(home, "bin")
	_ = os.MkdirAll(bin, 0o755)
	if git, err := exec.LookPath("git"); err == nil {
		_ = os.Symlink(git, filepath.Join(bin, "git"))
	}
	t.Setenv("PATH", bin)
	return Options{Home: home, Exe: "/opt/dgm/bin/dgm", DocsDir: filepath.Join(home, "docs")}
}

func connectAll(t *testing.T, id string, o Options) *Plan {
	t.Helper()
	p, err := PlanConnect(id, o)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestConnectWritesFilesAndIsIdempotent(t *testing.T) {
	for _, id := range []string{"cursor", "codex", "gemini", "antigravity", "vscode", "omp", "devin"} {
		t.Run(id, func(t *testing.T) {
			o := opts(t)
			connectAll(t, id, o)
			again, err := PlanConnect(id, o)
			if err != nil {
				t.Fatal(err)
			}
			if again.Changes() {
				for _, s := range again.Steps {
					if s.apply != nil {
						t.Errorf("second connect still wants: %s", s.Note)
					}
				}
			}
			st, _ := StatusOf(id, o)
			if st.Instructions != StateOK || st.Tools != StateOK {
				t.Fatalf("status after connect: %+v", st)
			}
		})
	}
}

func TestConnectHookFiles(t *testing.T) {
	o := opts(t)
	connectAll(t, "cursor", o)
	b, _ := os.ReadFile(filepath.Join(o.Home, ".cursor", "hooks.json"))
	if !strings.HasPrefix(string(b), "{\n  \"version\": 1") || !strings.Contains(string(b), "review hook session --agent cursor") {
		t.Fatalf("cursor hooks.json:\n%s", b)
	}
	connectAll(t, "gemini", o)
	b, _ = os.ReadFile(filepath.Join(o.Home, ".gemini", "settings.json"))
	for _, want := range []string{`"SessionStart"`, `"BeforeAgent"`, `"exit_plan_mode"`, "review hook plan --agent gemini", `"mcpServers"`} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("gemini settings missing %s:\n%s", want, b)
		}
	}
	if review.PlansFor(o.DocsDir, "gemini", "") != review.PlansInApp {
		t.Fatal("connecting an agent without a session variable should open its plans in the app")
	}
	connectAll(t, "omp", o)
	b, _ = os.ReadFile(filepath.Join(o.Home, ".omp", "agent", "extensions", "dogumentor.ts"))
	if !strings.Contains(string(b), `const DGM = "/opt/dgm/bin/dgm"`) || !strings.Contains(string(b), "plan_review_requested") {
		t.Fatalf("omp extension:\n%s", b)
	}
}

func TestDisconnectLeavesOtherContentAlone(t *testing.T) {
	o := opts(t)
	path := filepath.Join(o.Home, ".gemini", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	orig := `{
  "theme": "dark",
  "hooks": {
    "AfterTool": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "my-logger"
          }
        ]
      }
    ]
  },
  "mcpServers": {
    "other": {
      "command": "x"
    }
  }
}
`
	if err := os.WriteFile(path, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	connectAll(t, "gemini", o)
	p, err := PlanDisconnect("gemini", o)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(p); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if string(b) != orig {
		t.Fatalf("disconnect should restore the file exactly, got:\n%s", b)
	}
	if review.PlansFor(o.DocsDir, "gemini", "") != review.PlansInEditor {
		t.Fatal("disconnect should show plans in the agent again")
	}
}

func TestAnotherToolsPlanHookIsKept(t *testing.T) {
	o := opts(t)
	path := filepath.Join(o.Home, ".gemini", "settings.json")
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	other := `{"hooks":{"BeforeTool":[{"matcher":"exit_plan_mode","hooks":[{"type":"command","command":"plannotator","timeout":345600}]}]}}`
	_ = os.WriteFile(path, []byte(other), 0o644)
	connectAll(t, "gemini", o)
	b, _ := os.ReadFile(path)
	if strings.Contains(string(b), "review hook plan") || !strings.Contains(string(b), "plannotator") {
		t.Fatalf("the other plan hook must stay in charge:\n%s", b)
	}
	if st, _ := StatusOf("gemini", o); st.PlanHook != StateOther {
		t.Fatalf("plan hook state = %s, want other", st.PlanHook)
	} else if st.Delivery != StateOK {
		t.Fatalf("delivery = %s; another tool's plan hook doesn't affect it", st.Delivery)
	}
	o.TakePlan = true
	connectAll(t, "gemini", o)
	b, _ = os.ReadFile(path)
	if !strings.Contains(string(b), "review hook plan") || strings.Contains(string(b), "plannotator") {
		t.Fatalf("--take-plan-hook should replace it:\n%s", b)
	}
}

func TestExistingClaudeHooksCount(t *testing.T) {
	o := opts(t)
	path := filepath.Join(o.Home, ".claude", "settings.json")
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	cur := `{"hooks":{"PermissionRequest":[{"matcher":"ExitPlanMode","hooks":[{"type":"command","command":"dgm review hook plan 2>/dev/null || true","timeout":86400}]}],"UserPromptSubmit":[{"hooks":[{"type":"command","command":"dgm review hook prompt 2>/dev/null || true","timeout":10}]}],"SessionStart":[{"matcher":"startup|resume","hooks":[{"type":"command","command":"dgm review hook session 2>/dev/null || true","timeout":10}]}]}}`
	_ = os.WriteFile(path, []byte(cur), 0o644)
	p, err := PlanConnect("claude-code", o)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range p.Steps {
		if s.Part == PartHooks && s.Kind != KindUpToDate {
			t.Fatalf("hooks added without --agent should count as set up: %+v", s)
		}
	}
}

func TestCopiedHooksAreReplaced(t *testing.T) {
	o := opts(t)
	path := filepath.Join(o.Home, ".codex", "hooks.json")
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	cur := `{"hooks":{
"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"guard.sh"}]}],
"PermissionRequest":[{"matcher":"ExitPlanMode","hooks":[{"type":"command","command":"dgm review hook plan 2>/dev/null || true"}]},{"hooks":[{"type":"command","command":"other-permission"}]}],
"SessionStart":[{"matcher":"startup|resume","hooks":[{"type":"command","command":"/x/dgm review hook session --agent claude-code 2>/dev/null || true"}]},{"hooks":[{"type":"command","command":"other-start >/dev/null 2>&1 && true"}]}],
"UserPromptSubmit":[{"hooks":[{"type":"command","command":"dgm review hook prompt"},{"type":"command","command":"other-prompt"}]}]}}`
	_ = os.WriteFile(path, []byte(cur), 0o644)
	if st, _ := StatusOf("codex", o); st.Delivery != StateUpdate {
		t.Fatalf("delivery = %s, want %s", st.Delivery, StateUpdate)
	}
	connectAll(t, "codex", o)
	b, _ := os.ReadFile(path)
	got := string(b)
	for _, gone := range []string{"review hook plan", "claude-code", "ExitPlanMode"} {
		if strings.Contains(got, gone) {
			t.Errorf("%q should be gone:\n%s", gone, got)
		}
	}
	for _, want := range []string{"guard.sh", "other-permission", "other-start >/dev/null 2>&1 && true", "other-prompt"} {
		if strings.Count(got, want) != 1 {
			t.Errorf("%q should be left alone:\n%s", want, got)
		}
	}
	for _, kind := range []string{"session", "prompt"} {
		if strings.Count(got, "review hook "+kind+" --agent codex") != 1 {
			t.Errorf("want one %s hook for codex:\n%s", kind, got)
		}
	}
	if strings.Index(got, "review hook session") > strings.Index(got, "other-start") {
		t.Errorf("the hook should be replaced where it stood:\n%s", got)
	}
	approve := func(keys ...string) {
		t.Helper()
		p := filepath.Join(o.Home, ".codex", "config.toml")
		b, _ := os.ReadFile(p)
		for _, k := range keys {
			b = append(b, "\n[hooks.state.\""+path+":"+k+"\"]\ntrusted_hash = \"sha256:x\"\n"...)
		}
		_ = os.WriteFile(p, b, 0o600)
	}
	approve("session_start:0:0", "session_start:1:0")
	if st, _ := StatusOf("codex", o); st.Delivery != StateApprove || st.Approve == "" {
		t.Fatalf("one hook isn't approved yet: %+v", st)
	}
	approve("user_prompt_submit:1:0")
	if st, _ := StatusOf("codex", o); st.Delivery != StateOK || st.Approve != "" {
		t.Fatalf("both hooks are approved: %+v", st)
	}
}
