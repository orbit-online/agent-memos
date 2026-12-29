package transport

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	agentmemos "github.com/orbit-online/agent-memos"
	"github.com/orbit-online/agent-memos/internal/store"
)

type getInput struct {
	Notification string `json:"notification" jsonschema:"N of the lookup memo:get:N, as written, e.g. topic=memo activity=authoring"`
}

type listInput struct {
	Name string `json:"name,omitempty" jsonschema:"N of the lookup memo:list:N; leave it out for memo:list"`
}

type showInput struct {
	Store string `json:"store" jsonschema:"the store: its name, or its path as the config or --store names it, embed:NAME for one memo ships"`
	Memo  string `json:"memo,omitempty" jsonschema:"a memo's slug, to show that memo; leave it out for the store's sections and its memos' slugs"`
}

type writeMemoInput struct {
	Store        string `json:"store" jsonschema:"the store: its name, or its path as the config or --store names it"`
	Memo         string `json:"memo" jsonschema:"the memo's slug"`
	Pragmas      []Item `json:"pragmas,omitempty" jsonschema:"the pragmas lines in order: keys filter, before, after, state, and @ extension properties; leave it out for none"`
	Annotations  []Item `json:"annotations,omitempty" jsonschema:"the annotations lines in order: keys rationale, provenance and @ extension properties; leave it out for none"`
	Instructions string `json:"instructions" jsonschema:"the instructions; leading and trailing blank lines are dropped"`
	BeforeMemo   string `json:"before_memo,omitempty" jsonschema:"the slug of a memo of the store to move this one right before in memo order (not the pragma before)"`
	AfterMemo    string `json:"after_memo,omitempty" jsonschema:"the slug of a memo of the store to move this one right after in memo order (not the pragma after)"`
	Hash         string `json:"hash,omitempty" jsonschema:"the hash show gave; the edit is refused when the file changed since"`
}

type deleteMemoInput struct {
	Store string `json:"store" jsonschema:"the store: its name, or its path as the config or --store names it"`
	Memo  string `json:"memo" jsonschema:"the memo's slug"`
	Hash  string `json:"hash,omitempty" jsonschema:"the hash show gave; the edit is refused when the file changed since"`
}

type dumpInput struct {
	Store string `json:"store" jsonschema:"an embedded store, embed:NAME"`
}

type injected struct {
	Attributes []string `json:"attributes" jsonschema:"the attributes a get call injects here, NAME=VALUE each"`
	Problems   []string `json:"problems" jsonschema:"the problems memo check reports, a line each; empty when there are none"`
}

type reportInput struct {
	Store string `json:"store,omitempty" jsonschema:"a store, by its name or its path as the config or --store names it, to report only its findings; leave it out for every store of the call"`
}

type createStoreInput struct {
	File        string `json:"file" jsonschema:"the store file's name, without .memo: letters, digits, ., _ and -"`
	Dir         string `json:"dir,omitempty" jsonschema:"the directory to create it in, an existing one as an absolute path or ~/...; leave it out for the config file's directory"`
	Name        string `json:"name" jsonschema:"the store's name, e.g. the user's own handle and what the store is about"`
	Description string `json:"description,omitempty" jsonschema:"one line on what the store holds"`
}

type setStoreInput struct {
	Store      string     `json:"store" jsonschema:"the store: its name, or its path as the config or --store names it"`
	Properties *[]Item    `json:"properties,omitempty" jsonschema:"store/properties: version, name, description and @ extension properties"`
	Imports    *[]Item    `json:"imports,omitempty" jsonschema:"store/imports: import=NAME, or ALIAS=NAME"`
	Types      *[]Item    `json:"types,omitempty" jsonschema:"store/types: an attribute name and its type"`
	Docs       *[]DocItem `json:"docs,omitempty" jsonschema:"store/docs: an attribute name or attribute, and its documentation"`
	Static     *[]Item    `json:"static,omitempty" jsonschema:"store/values/static: an attribute name and its value"`
	Hash       string     `json:"hash,omitempty" jsonschema:"the hash show gave; the edit is refused when the file changed since"`
}

type written struct {
	Hash     string   `json:"hash" jsonschema:"SHA-256 of the file as written, for the next edit"`
	Warnings []string `json:"warnings,omitempty" jsonschema:"what memo lint finds in the store after the edit that it didn't before, a line per finding"`
}

type report struct {
	Findings []string `json:"findings" jsonschema:"a line per finding, as the command line prints it: LEVEL: NAME: DETAIL; empty when there are none"`
}

func linted(ctx context.Context, svc Service, arg string, edit func() (string, error)) (*mcp.CallToolResult, written, error) {
	all := svc.withAll()
	before, _ := all.Findings(ctx, true, arg)
	h, err := edit()
	if err != nil {
		return nil, written{}, err
	}
	after, _ := all.Findings(ctx, true, arg)
	return nil, written{h, TextLines(true, newProblems(before, after))}, nil
}

func text(b []byte) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}
}

// addTool hands every tool the context and service of its call, so whatever
// injector a tool runs ends with the call and sees the transport and `_meta`
// of that call. It reads the config once per call: a call sees one config,
// and the next call sees a change.
func addTool[In, Out any](s *mcp.Server, svc Service, setup func() Setup, t *mcp.Tool, h func(context.Context, Service, In) (*mcp.CallToolResult, Out, error)) {
	mcp.AddTool(s, t, func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
		return h(ctx, mcpCall(svc, setup, req), in)
	})
}

// docs/mcp.md defines the `_meta` that injectors see for each protocol
// version.
func mcpCall(svc Service, setup func() Setup, req *mcp.CallToolRequest) Service {
	svc.Setup = setup()
	svc.Caller.Transport = "mcp"
	// MCP carries answers as JSON strings, which hold only valid UTF-8.
	svc.Transmits = utf8.ValidString
	if req == nil {
		return svc
	}
	var meta map[string]any
	if req.Params != nil {
		meta = req.Params.GetMeta()
	}
	// The version the call declares, since req.ProtocolVersion() falls back
	// to the one the client requested in initialize.
	if v, _ := meta[mcp.MetaKeyProtocolVersion].(string); v < "2026-07-28" {
		meta = nil
		if req.Session != nil {
			if p := req.Session.InitializeParams(); p != nil && p.ClientInfo != nil {
				meta = map[string]any{mcp.MetaKeyClientInfo: p.ClientInfo}
			}
		}
	}
	if meta == nil {
		return svc
	}
	b, err := json.Marshal(meta)
	switch {
	case err != nil:
	case len(b) > maxMCPMeta:
		svc.RequestProblems = append(svc.RequestProblems, store.Problem{Name: PMCPMeta,
			Msg: "MEMO_MCP_META would be " + strconv.Itoa(len(b)) + " bytes, above the limit of " + strconv.Itoa(maxMCPMeta) + " bytes: injectors run without it"})
	default:
		svc.Caller.MCPMeta = string(b)
	}
	return svc
}

// Windows allows 32767 characters for an environment variable, its name,
// the = and the terminator included. Linux allows 128 KiB.
const maxMCPMeta = 32767 - len("MEMO_MCP_META=") - 1

const PMCPMeta = "mcp-meta"

const (
	mcpInstructions = "If the instructions of the user don't have you start the session with `memo`, " +
		"offer the user to add what the get tool returns for the notification session.phase=init to their instruction file."
	mcpInstructionsNoConfig = "`memo` has no config file yet. Offer the user to set it up. " +
		"On their go, call the get tool with the notification doc=setup/setting-up-memo and take them through it, one step at a time."
	getNoConfig = "`memo` has no config file yet: offer the user to set it up, " +
		"and on their go carry out `memo:get:doc=setup/setting-up-memo` and follow what it returns."
)

//go:embed icon.png
var mcpIcon []byte

func NewMCP(base Service, setup func() Setup) *mcp.Server {
	passOnly := "What `memo` can find out about you is added to every call, so pass only what the lookup names."
	getDescription := "Carries out the lookup `memo:get:N`: the instructions that cover the notification N. " + passOnly
	instructions := mcpInstructions
	if setup().NoConfig {
		getDescription += " " + getNoConfig
		instructions = mcpInstructionsNoConfig
	}
	s := mcp.NewServer(&mcp.Implementation{
		Name: "memo", Title: "Agent memos", Version: base.Version,
		Icons: []mcp.Icon{{
			Source:   "data:image/png;base64," + base64.StdEncoding.EncodeToString(mcpIcon),
			MIMEType: "image/png",
			Sizes:    []string{"64x64"},
		}},
	}, &mcp.ServerOptions{Instructions: instructions})
	addTool(s, base, setup, &mcp.Tool{
		Name:        "get",
		Description: getDescription,
	}, func(ctx context.Context, svc Service, in getInput) (*mcp.CallToolResult, any, error) {
		return text(svc.Get(ctx, []byte(in.Notification))), nil, nil
	})
	addTool(s, base, setup, &mcp.Tool{
		Name:        "list",
		Description: "Carries out the lookup `memo:list` (no name) or `memo:list:N`: the attribute names to pass, or the values of N. " + passOnly,
	}, func(ctx context.Context, svc Service, in listInput) (*mcp.CallToolResult, any, error) {
		if err := CheckName(in.Name); err != nil {
			return nil, nil, err
		}
		return text(svc.List(ctx, in.Name)), nil, nil
	})
	addTool(s, base, setup, &mcp.Tool{
		Name:        "check",
		Description: "Reports the problems of the stores and their injectors, as `memo check` does: what makes `memo` leave memos out or a store unusable.",
	}, func(ctx context.Context, svc Service, in reportInput) (*mcp.CallToolResult, report, error) {
		ps, err := svc.Findings(ctx, false, in.Store)
		return nil, report{append([]string{}, TextLines(false, ps)...)}, err
	})
	addTool(s, base, setup, &mcp.Tool{
		Name:        "lint",
		Description: "Reports the likely mistakes in the stores, as `memo lint` does: things that load but probably don't do what the author meant.",
	}, func(ctx context.Context, svc Service, in reportInput) (*mcp.CallToolResult, report, error) {
		ps, err := svc.Findings(ctx, true, in.Store)
		return nil, report{append([]string{}, TextLines(true, ps)...)}, err
	})
	addTool(s, base, setup, &mcp.Tool{
		Name:        "injected",
		Description: "Shows what `memo` adds to every get and list call here without being asked: the injected attributes, as `memo show injected` prints them, with the problems that keep stores from injecting.",
	}, func(ctx context.Context, svc Service, _ struct{}) (*mcp.CallToolResult, injected, error) {
		attrs, ps := svc.Injected(ctx)
		out := injected{Attributes: []string{}, Problems: append([]string{}, TextLines(false, ps)...)}
		for _, a := range attrs {
			out.Attributes = append(out.Attributes, a.Name+"="+a.Value)
		}
		return nil, out, nil
	})
	addTool(s, base, setup, &mcp.Tool{
		Name:        "dump",
		Description: "Gives an embedded store as `memo` ships it, as `memo dump` prints it: to read it whole, or to save a copy the user lists in the config in its place, which edits can then change.",
	}, func(_ context.Context, svc Service, in dumpInput) (*mcp.CallToolResult, any, error) {
		name, ok := strings.CutPrefix(in.Store, Embed)
		src, err := agentmemos.Store(name)
		if !ok || err != nil {
			return nil, nil, errors.New("memo ships no store " + in.Store)
		}
		return text(src), nil, nil
	})
	edits := "Every edit keeps the rest of the file byte for byte, is refused when the stores would have problems they didn't have, and never changes store/values/dynamic or store/bin/: no edit makes memo run something else."
	lints := "The result lists what `memo lint` finds in the store after the edit that it didn't before."
	addTool(s, base, setup, &mcp.Tool{
		Name:        "show",
		Description: "Shows a store's sections an edit may change, with its memos' slugs, or one memo: its pragmas, annotations and instructions. Items are the lines that read; comments and broken lines are left out and edits keep them. The hash is for the next edit.",
	}, func(_ context.Context, svc Service, in showInput) (*mcp.CallToolResult, Shown, error) {
		sh, err := svc.Show(in.Store, in.Memo)
		return nil, sh, err
	})
	addTool(s, base, setup, &mcp.Tool{
		Name:        "write_memo",
		Description: "Creates or replaces a memo of a store file: its pragmas, annotations and instructions, as show gives them. Memo order decides the order of answers where pragmas don't: a new memo goes last, a replaced one keeps its place, and before_memo or after_memo moves either next to another memo. Lines that stay keep their bytes. " + edits + " " + lints,
	}, func(ctx context.Context, svc Service, in writeMemoInput) (*mcp.CallToolResult, written, error) {
		return linted(ctx, svc, in.Store, func() (string, error) {
			return svc.WriteMemo(in.Store, in.Hash, MemoEdit{Slug: in.Memo, Pragmas: in.Pragmas, Annotations: in.Annotations, Instructions: in.Instructions,
				BeforeMemo: in.BeforeMemo, AfterMemo: in.AfterMemo})
		})
	})
	addTool(s, base, setup, &mcp.Tool{
		Name:        "delete_memo",
		Description: "Removes a memo from a store file, every entry of it. " + edits + " " + lints,
	}, func(ctx context.Context, svc Service, in deleteMemoInput) (*mcp.CallToolResult, written, error) {
		return linted(ctx, svc, in.Store, func() (string, error) { return svc.DeleteMemo(in.Store, in.Hash, in.Memo) })
	})
	addTool(s, base, setup, &mcp.Tool{
		Name:        "set_store",
		Description: "Sets sections of a store file to the items given, as show gives them: a section left out stays as it is, an empty one is removed. Lines that stay keep their bytes. " + edits + " " + lints,
	}, func(ctx context.Context, svc Service, in setStoreInput) (*mcp.CallToolResult, written, error) {
		return linted(ctx, svc, in.Store, func() (string, error) {
			return svc.SetStore(in.Store, in.Hash, StoreEdit{Properties: in.Properties, Imports: in.Imports, Types: in.Types, Docs: in.Docs, Static: in.Static})
		})
	})
	addTool(s, base, setup, &mcp.Tool{
		Name:        "create_store",
		Description: "Creates a new store file with no memos, next to the config file or in the directory given, and never replaces one. It doesn't change the config. When the config already loads the file (a glob that matches it), the result says so and the other edits reach it at once; otherwise the user adds the entry the result gives to the config's stores list. When the config doesn't exist yet, the result gives the whole file for the user to create.",
	}, func(_ context.Context, svc Service, in createStoreInput) (*mcp.CallToolResult, Created, error) {
		c, err := svc.CreateStore(setup, in.File, in.Name, in.Description, in.Dir)
		return nil, c, err
	})
	return s
}

func ServeMCP(ctx context.Context, svc Service, setup func() Setup, in io.Reader, out io.Writer) error {
	s := &mcpStdio{in: bufio.NewReader(in), out: out}
	srv := NewMCP(svc, setup)
	// The SDK doesn't end the context of a request with ctx, and the end of
	// ctx has to end the injectors of the calls in flight.
	srv.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(rctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			rctx, cancel := context.WithCancel(rctx)
			defer cancel()
			defer context.AfterFunc(ctx, cancel)()
			return next(rctx, method, req)
		}
	})
	// mcpStdio bounds the lines.
	return srv.Run(ctx, &mcp.IOTransport{Reader: s, Writer: s, MaxLineLength: -1})
}

// mcpStdio hands the SDK only lines that its decoder accepts, as the SDK ends
// the session on the first message it can't decode. It answers any other line
// with an error itself and drops it. The SDK writes one message per Write call,
// and the lock keeps an error reply from landing inside one.
type mcpStdio struct {
	in      *bufio.Reader
	line    []byte
	pending []byte
	err     error
	mu      sync.Mutex
	out     io.Writer
}

func (s *mcpStdio) Read(p []byte) (int, error) {
	for len(s.pending) == 0 {
		if s.err != nil {
			return 0, s.err
		}
		// The buffer of a long line isn't kept for the rest of the session.
		if cap(s.line) > 64<<10 {
			s.line = nil
		}
		s.line = s.line[:0]
		for {
			var chunk []byte
			chunk, s.err = s.in.ReadSlice('\n')
			if len(s.line) <= mcp.DefaultMaxLineLength {
				s.line = append(s.line, chunk...)
			}
			if s.err != bufio.ErrBufferFull {
				break
			}
		}
		if err := s.take(bytes.TrimSuffix(s.line, []byte("\n"))); err != nil {
			return 0, err
		}
	}
	n := copy(p, s.pending)
	s.pending = s.pending[n:]
	return n, nil
}

// take queues a line for the SDK or answers it with an error. An over-long
// line is skipped, so that one message can't end the session.
func (s *mcpStdio) take(line []byte) error {
	if len(line) > mcp.DefaultMaxLineLength {
		return s.reply(jsonrpc.CodeInvalidRequest, nil)
	}
	// The SDK takes only a line end after a message, so the space goes.
	line = bytes.Trim(line, " \t\r")
	if len(line) == 0 {
		return nil
	}
	if !json.Valid(line) {
		return s.reply(jsonrpc.CodeParseError, nil)
	}
	// memo answers no batches: the SDK ends the session on some of them.
	if line[0] == '[' {
		return s.reply(jsonrpc.CodeInvalidRequest, nil)
	}
	if _, err := jsonrpc.DecodeMessage(line); err != nil {
		return s.reply(jsonrpc.CodeInvalidRequest, requestID(line))
	}
	s.pending = append(line, '\n')
	return nil
}

// requestID returns the id of a request as JSON, or nil when it has none.
func requestID(line []byte) []byte {
	var m struct {
		ID any `json:"id"`
	}
	d := json.NewDecoder(bytes.NewReader(line))
	d.UseNumber()
	if d.Decode(&m) != nil {
		return nil
	}
	if id, err := jsonrpc.MakeID(m.ID); err != nil || !id.IsValid() {
		return nil
	}
	b, _ := json.Marshal(m.ID)
	return b
}

func (s *mcpStdio) reply(code int64, id []byte) error {
	msg := "Invalid Request"
	if code == jsonrpc.CodeParseError {
		msg = "Parse error"
	}
	if id == nil {
		id = []byte("null")
	}
	_, err := s.Write(fmt.Appendf(nil, `{"jsonrpc":"2.0","id":%s,"error":{"code":%d,"message":%q}}`+"\n", id, code, msg))
	return err
}

func (s *mcpStdio) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.out.Write(p)
}

// Close leaves the streams open: they belong to the process.
func (s *mcpStdio) Close() error { return nil }
