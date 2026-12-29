package main

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

func TestClaudeHook(t *testing.T) {
	for _, c := range []struct{ event, agent, tool, input, want string }{
		{"PreToolUse", "", "Bash", `{"command":"memo get"}`, ""},
		{"PreToolUse", "", "mcp__memo__get", `{"notification":"topic=x"}`, ""},
		{"PostToolUse", "a", "Bash", `{"command":"memo get"}`, ""},
		{"PreToolUse", "a", "mcp__other__get", `{"notification":"topic=x"}`, ""},
		{"PreToolUse", "a", "Bash", `{"command":"export MEMO_CLAUDE_SUBAGENT=1; ls"}`, ""},
		{"PreToolUse", "a", "mcp__memo__get", `{"notification":"session.origin=manual"}`, ""},
		{"PreToolUse", "a", "mcp__memo__get", `{"notification":"topic=x"}`, `{"notification":"topic=x session.origin=agent"}`},
		{"PreToolUse", "a", "mcp__plugin_agent-memos_memo__get", `{"notification":"session.phase=start"}`, `{"notification":"session.phase=start session.origin=agent"}`},
		{"PreToolUse", "a", "Bash", `{"command":"ls\nmemo get -- topic=x","timeout":50}`, `{"command":"export MEMO_CLAUDE_SUBAGENT=1; ls\nmemo get -- topic=x","timeout":50}`},
	} {
		in, err := json.Marshal(map[string]any{
			"hook_event_name": c.event, "agent_id": c.agent, "tool_name": c.tool, "tool_input": json.RawMessage(c.input),
		})
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := claudeHook(bytes.NewReader(in), &out); err != nil {
			t.Fatal(err)
		}
		want := c.want
		if want != "" {
			want = `{"hookSpecificOutput":{"hookEventName":"PreToolUse","updatedInput":` + want + `}}`
		}
		if got := strings.TrimSpace(out.String()); got != want {
			t.Errorf("%s: got %q, want %q", in, got, want)
		}
	}
}

func TestClaudeHookCLI(t *testing.T) {
	cmd := exec.Command(build(t), "hook", "claude-code")
	cmd.Stdin = strings.NewReader(`{"hook_event_name":"PreToolUse","agent_id":"a","tool_name":"Bash","tool_input":{"command":"memo show injected"}}`)
	if out, err := cmd.CombinedOutput(); err != nil || !bytes.Contains(out, []byte("export MEMO_CLAUDE_SUBAGENT=1; memo show injected")) {
		t.Fatalf("hook: %v: %s", err, out)
	}
}
