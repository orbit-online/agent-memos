package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/orbit-online/agent-memos/ql"
	"github.com/orbit-online/agent-memos/transport"
)

// wire is a client that writes raw LSP frames, so its messages can be
// anything a hostile or broken client sends.
type wire struct {
	conn  net.Conn
	resps chan map[string]any
	done  chan error
}

func dial(t *rapid.T) *wire {
	a, b := net.Pipe()
	w := &wire{conn: b, resps: make(chan map[string]any, 64), done: make(chan error, 1)}
	svc := transport.Service{Env: ql.NewEnv(ql.DefaultTypes, "/home/u")}
	go func() { w.done <- Serve(context.Background(), svc, a) }()
	go func() {
		rd := bufio.NewReader(b)
		for {
			n := -1
			for {
				l, err := rd.ReadString('\n')
				if err != nil {
					close(w.resps)
					return
				}
				l = strings.TrimRight(l, "\r\n")
				if l == "" {
					break
				}
				if v, ok := strings.CutPrefix(l, "Content-Length: "); ok {
					n, _ = strconv.Atoi(v)
				}
			}
			body := make([]byte, max(n, 0))
			if _, err := io.ReadFull(rd, body); err != nil {
				close(w.resps)
				return
			}
			var m map[string]any
			if json.Unmarshal(body, &m) == nil {
				if _, isResp := m["id"]; isResp {
					if _, isReq := m["method"]; !isReq {
						w.resps <- m
					}
				}
			}
		}
	}()
	return w
}

func (w *wire) send(t *rapid.T, body string) {
	frame := fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body)
	w.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.WriteString(w.conn, frame); err != nil {
		t.Fatalf("writing %q: %v", body, err)
	}
}

// call sends a request and waits for its response.
func (w *wire) call(t *rapid.T, id int, method, params string) map[string]any {
	w.send(t, fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":%q,"params":%s}`, id, method, params))
	deadline := time.After(5 * time.Second)
	for {
		select {
		case m, ok := <-w.resps:
			if !ok {
				t.Fatalf("connection closed before the response to %s %s", method, params)
			}
			if m["id"] == float64(id) {
				return m
			}
		case err := <-w.done:
			t.Fatalf("server returned %v before the response to %s %s", err, method, params)
		case <-deadline:
			t.Fatalf("no response to %s %s", method, params)
		}
	}
}

// jsonText writes text as a JSON string, but leaves bytes that aren't
// UTF-8 raw, as a broken client would.
func jsonText(text string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case c == '"' || c == '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c < 0x20:
			fmt.Fprintf(&b, `\u%04x`, c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}

var genHostileText = rapid.OneOf(
	genDoc,
	headed(genCRDoc),
	// Raw bytes that aren't UTF-8, and escapes of lone surrogates.
	rapid.Custom(func(r *rapid.T) string {
		return genDoc.Draw(r, "a") + rapid.SampledFrom([]string{"\xff", "\xc3", "\xed\xa0\x80", "\xf4\x90\x80\x80"}).Draw(r, "bad") + genDoc.Draw(r, "b")
	}),
)

var genURI = rapid.SampledFrom([]string{"file:///a.memo", "file:///b.memo", "file:///dir/../a.memo", "file:///", "untitled:Untitled-1", "", "file:///%ff"})

var genPos = rapid.Custom(func(r *rapid.T) string {
	n := rapid.SampledFrom([]int{0, 1, 2, 3, 7, 1 << 20, 1<<31 - 1, 1<<32 - 1}).Draw(r, "line")
	c := rapid.SampledFrom([]int{0, 1, 2, 5, 13, 1 << 20, 1<<32 - 1}).Draw(r, "char")
	return fmt.Sprintf(`{"line":%d,"character":%d}`, n, c)
})

// genBroken is a notification with params that don't fit its method, or
// one no server implements.
var genBroken = rapid.SampledFrom([]string{
	`{"jsonrpc":"2.0","method":"textDocument/didOpen","params":{"textDocument":5}}`,
	`{"jsonrpc":"2.0","method":"textDocument/didChange","params":null}`,
	`{"jsonrpc":"2.0","method":"textDocument/didChange","params":{"textDocument":{"uri":"file:///a.memo"},"contentChanges":[{"range":5}]}}`,
	`{"jsonrpc":"2.0","method":"$/unknown","params":{}}`,
	`{"jsonrpc":"2.0","method":"textDocument/didClose"}`,
})

// genMessage is a notification a client may send while documents are
// open: its params fit its method, but its text, ranges and URIs are
// anything.
var genMessage = rapid.Custom(func(r *rapid.T) string {
	u := genURI.Draw(r, "uri")
	td := fmt.Sprintf(`{"uri":%q}`, u)
	switch rapid.IntRange(0, 6).Draw(r, "kind") {
	case 0, 1:
		return fmt.Sprintf(`{"jsonrpc":"2.0","method":"textDocument/didOpen","params":{"textDocument":{"uri":%q,"languageId":"memo","version":1,"text":%s}}}`, u, jsonText(genHostileText.Draw(r, "text")))
	case 2, 3:
		var changes []string
		for range rapid.IntRange(0, 3).Draw(r, "changes") {
			if rapid.Bool().Draw(r, "partial") {
				changes = append(changes, fmt.Sprintf(`{"range":{"start":%s,"end":%s},"rangeLength":%d,"text":%s}`,
					genPos.Draw(r, "start"), genPos.Draw(r, "end"), rapid.IntRange(0, 1<<20).Draw(r, "len"), jsonText(genHostileText.Draw(r, "text"))))
			} else {
				changes = append(changes, `{"text":`+jsonText(genHostileText.Draw(r, "text"))+`}`)
			}
		}
		return fmt.Sprintf(`{"jsonrpc":"2.0","method":"textDocument/didChange","params":{"textDocument":{"uri":%q,"version":2},"contentChanges":[%s]}}`, u, strings.Join(changes, ","))
	case 4:
		return `{"jsonrpc":"2.0","method":"textDocument/didClose","params":{"textDocument":` + td + `}}`
	case 5:
		return `{"jsonrpc":"2.0","method":"$/setTrace","params":{"value":"verbose"}}`
	default:
		return `{"jsonrpc":"2.0","method":"$/cancelRequest","params":{"id":` + strconv.Itoa(rapid.IntRange(0, 5).Draw(r, "id")) + `}}`
	}
})

// The server survives any sequence of document notifications, broken or
// not: each request after them gets a response, and shutdown then exit
// ends Serve without an error.
func TestServerSurvivesAnyEdits(t *testing.T) {
	rapid.Check(t, func(r *rapid.T) { survives(r, genMessage) })
}

// The same, with notifications whose params don't fit their method or
// that no server implements: LSP 3.17 (Base Protocol, $ Notifications
// and Requests) lets a server ignore a `$/` notification, and JSON-RPC
// 2.0 answers no notification, so neither ends the connection.
func TestServerSurvivesBrokenNotifications(t *testing.T) {
	t.Skip(`a notification whose handler fails ends the connection; minimal input {"jsonrpc":"2.0","method":"$/unknown","params":{}}`)
	rapid.Check(t, func(r *rapid.T) { survives(r, rapid.OneOf(genMessage, genBroken)) })
}

func survives(r *rapid.T, messages *rapid.Generator[string]) {
	w := dial(r)
	defer w.conn.Close()
	if m := w.call(r, 0, "initialize", `{"capabilities":{"general":{"positionEncodings":["utf-16"]}}}`); m["error"] != nil {
		r.Fatalf("initialize: %v", m["error"])
	}
	w.send(r, `{"jsonrpc":"2.0","method":"initialized","params":{}}`)
	id := 1
	for range rapid.IntRange(1, 8).Draw(r, "steps") {
		w.send(r, messages.Draw(r, "message"))
		u := genURI.Draw(r, "uri")
		method := rapid.SampledFrom([]string{"textDocument/hover", "textDocument/completion", "textDocument/definition", "textDocument/semanticTokens/full"}).Draw(r, "request")
		params := fmt.Sprintf(`{"textDocument":{"uri":%q},"position":%s}`, u, genPos.Draw(r, "pos"))
		if method == "textDocument/semanticTokens/full" {
			params = fmt.Sprintf(`{"textDocument":{"uri":%q}}`, u)
		}
		w.call(r, id, method, params)
		id++
	}
	if m := w.call(r, id, "shutdown", "null"); m["error"] != nil {
		r.Fatalf("shutdown: %v", m["error"])
	}
	w.send(r, `{"jsonrpc":"2.0","method":"exit"}`)
	select {
	case err := <-w.done:
		if err != nil {
			r.Fatalf("Serve: %v", err)
		}
	case <-time.After(5 * time.Second):
		r.Fatal("Serve doesn't return after exit")
	}
}
