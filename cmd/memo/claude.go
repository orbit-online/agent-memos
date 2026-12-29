package main

import (
	"encoding/json"
	"io"
	"strings"

	"github.com/orbit-online/agent-memos/internal/ql"
)

func claudeHook(r io.Reader, w io.Writer) error {
	var event struct {
		Event string         `json:"hook_event_name"`
		Agent string         `json:"agent_id"`
		Tool  string         `json:"tool_name"`
		Input map[string]any `json:"tool_input"`
	}
	dec := json.NewDecoder(r)
	dec.UseNumber()
	if err := dec.Decode(&event); err != nil {
		return err
	}
	if event.Event != "PreToolUse" || event.Agent == "" {
		return nil
	}
	switch event.Tool {
	case "Bash":
		const prefix = "export MEMO_CLAUDE_SUBAGENT=1; "
		cmd, _ := event.Input["command"].(string)
		if cmd == "" || strings.HasPrefix(cmd, prefix) {
			return nil
		}
		event.Input["command"] = prefix + cmd
	case "mcp__memo__get", "mcp__plugin_agent-memos_memo__get":
		n, ok := event.Input["notification"].(string)
		if !ok {
			return nil
		}
		call := ql.Env{}.Read([]byte(n), nil, nil)
		if len(call.Notification.Values("session.origin")) > 0 {
			return nil
		}
		event.Input["notification"] = n + " session.origin=agent"
	default:
		return nil
	}
	return json.NewEncoder(w).Encode(map[string]any{
		"hookSpecificOutput": map[string]any{
			"hookEventName": event.Event,
			"updatedInput":  event.Input,
		},
	})
}
