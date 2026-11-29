package transport

import (
	"context"
	"encoding/json"
	"errors"
	"runtime/debug"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	agentmemos "github.com/orbit-online/agent-memos"
)

type getInput struct {
	Notification string `json:"notification" jsonschema:"N of the lookup memo:get:N, as written, e.g. topic=memos activity=coding"`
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
	Annotations  []Item `json:"annotations,omitempty" jsonschema:"the annotations lines in order: keys rationale and @ extension properties; leave it out for none"`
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
	Store string `json:"store" jsonschema:"an embedded store, embed:NAME or NAME"`
}

// injected is the result of the injected tool.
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

// written is the result of an edit.
type written struct {
	Hash     string   `json:"hash" jsonschema:"SHA-256 of the file as written, for the next edit"`
	Warnings []string `json:"warnings,omitempty" jsonschema:"what memo lint finds in the store after the edit that it didn't before, a line per finding"`
}

// report is the result of check and lint.
type report struct {
	Findings []string `json:"findings" jsonschema:"a line per finding, as the command line prints it: LEVEL: NAME: DETAIL; empty when there are none"`
}

// linted runs an edit of the store arg names and adds to its result the
// lint findings in the store that the edit added, compared without their
// lines, which an edit moves.
func linted(svc Service, arg string, edit func() (string, error)) (*mcp.CallToolResult, written, error) {
	before, _ := svc.Findings(true, arg)
	h, err := edit()
	if err != nil {
		return nil, written{}, err
	}
	after, _ := svc.Findings(true, arg)
	return nil, written{h, TextLines(true, newProblems(before, after))}, nil
}

func text(b []byte) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}
}

// mcpCall is svc for one call through MCP: its injectors see the call's
// `_meta` from protocol version 2026-07-28 on. Before that version a
// client names itself only once, in initialize, so its injectors see a
// `_meta` holding that client info under the key the later versions put
// it in: Claude Desktop starts every server it doesn't run on its own
// Node at the earlier version. docs/mcp.md defines it; the spec leaves
// such variables to the implementation (memo.md, Injectors 2).
func mcpCall(svc Service, req *mcp.CallToolRequest) Service {
	svc.Caller.Transport = "mcp"
	if req == nil {
		return svc
	}
	var meta map[string]any
	if req.ProtocolVersion() >= "2026-07-28" {
		if req.Params != nil {
			meta = req.Params.GetMeta()
		}
	} else if req.Session != nil {
		if p := req.Session.InitializeParams(); p != nil && p.ClientInfo != nil {
			meta = map[string]any{mcp.MetaKeyClientInfo: p.ClientInfo}
		}
	}
	if meta == nil {
		return svc
	}
	if b, err := json.Marshal(meta); err == nil {
		svc.Caller.MCPMeta = string(b)
	}
	return svc
}

// NewMCP returns an MCP server with the tools get and list over svc,
// and show, write_memo, delete_memo and set_store, which edit its store
// files but never their injectors or programs (see Locked). It loads the
// stores on every call, so edits show up without a restart.
// JSON strings carry only UTF-8, which txtar stores and the calls they
// arrive in already are, so no byte of an answer is changed.
// mcpInstructions start an agent on memo, through the command line where
// it has one, since only a lookup from there carries path and the
// environment of the session; embed:usage's memos then say how
// lookups map to these tools.
const mcpInstructions = "Start the session with the lookup session.phase=start: if you can run shell commands, run `memo get -- 'session.phase=start'`, " +
	"otherwise call the get tool with the notification session.phase=start. Follow what it returns."

func NewMCP(svc Service) *mcp.Server {
	version := "devel"
	if bi, ok := debug.ReadBuildInfo(); ok {
		version = bi.Main.Version
	}
	passOnly := "What memo can find out about you is added to every call, so pass only what the lookup names."
	s := mcp.NewServer(&mcp.Implementation{Name: "memo", Title: "Agent memos", Version: version}, &mcp.ServerOptions{Instructions: mcpInstructions})
	mcp.AddTool(s, &mcp.Tool{
		Name:        "get",
		Description: "Carries out the lookup `memo:get:N`: the instructions that cover the notification N. " + passOnly,
	}, func(_ context.Context, req *mcp.CallToolRequest, in getInput) (*mcp.CallToolResult, any, error) {
		return text(mcpCall(svc, req).Get([]byte(in.Notification))), nil, nil
	})
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list",
		Description: "Carries out the lookup `memo:list` (no name) or `memo:list:N`: the attribute names to pass, or the values of N. " + passOnly,
	}, func(_ context.Context, req *mcp.CallToolRequest, in listInput) (*mcp.CallToolResult, any, error) {
		if err := CheckName(in.Name); err != nil {
			return nil, nil, err
		}
		return text(mcpCall(svc, req).List(in.Name)), nil, nil
	})
	mcp.AddTool(s, &mcp.Tool{
		Name:        "check",
		Description: "Reports the problems of the stores and their injectors, as memo check does: what makes memo leave memos out or a store unusable.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, in reportInput) (*mcp.CallToolResult, report, error) {
		ps, err := svc.Findings(false, in.Store)
		return nil, report{append([]string{}, TextLines(false, ps)...)}, err
	})
	mcp.AddTool(s, &mcp.Tool{
		Name:        "lint",
		Description: "Reports the likely mistakes in the stores, as memo lint does: things that load but probably don't do what the author meant.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, in reportInput) (*mcp.CallToolResult, report, error) {
		ps, err := svc.Findings(true, in.Store)
		return nil, report{append([]string{}, TextLines(true, ps)...)}, err
	})
	mcp.AddTool(s, &mcp.Tool{
		Name:        "injected",
		Description: "Shows what memo adds to every get and list call here without being asked: the injected attributes, as memo show injected prints them, with the problems that keep stores from injecting.",
	}, func(_ context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, injected, error) {
		attrs, ps := mcpCall(svc, req).Injected()
		out := injected{Attributes: []string{}, Problems: append([]string{}, TextLines(false, ps)...)}
		for _, a := range attrs {
			out.Attributes = append(out.Attributes, a.Name+"="+a.Value)
		}
		return nil, out, nil
	})
	mcp.AddTool(s, &mcp.Tool{
		Name:        "dump",
		Description: "Gives an embedded store as memo ships it, as memo dump prints it: to read it whole, or to save a copy the user lists in the config in its place, which edits can then change.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, in dumpInput) (*mcp.CallToolResult, any, error) {
		name := strings.TrimPrefix(in.Store, Embed)
		src, ok := agentmemos.Store(name)
		if !ok {
			return nil, nil, errors.New("memo ships no store " + Embed + name)
		}
		return text(src), nil, nil
	})
	edits := "Every edit keeps the rest of the file byte for byte, is refused when the stores would have problems they didn't have, and never changes store/values/dynamic or store/bin/: no edit makes memo run something else."
	lints := "The result lists what memo lint finds in the store after the edit that it didn't before."
	mcp.AddTool(s, &mcp.Tool{
		Name:        "show",
		Description: "Shows a store's sections an edit may change, with its memos' slugs, or one memo: its pragmas, annotations and instructions. Items are the lines that read; comments and broken lines are left out and edits keep them. The hash is for the next edit.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, in showInput) (*mcp.CallToolResult, Shown, error) {
		sh, err := svc.Show(in.Store, in.Memo)
		return nil, sh, err
	})
	mcp.AddTool(s, &mcp.Tool{
		Name:        "write_memo",
		Description: "Creates or replaces a memo of a store file: its pragmas, annotations and instructions, as show gives them. Memo order decides the order of answers where pragmas don't: a new memo goes last, a replaced one keeps its place, and before_memo or after_memo moves either next to another memo. Lines that stay keep their bytes. " + edits + " " + lints,
	}, func(_ context.Context, _ *mcp.CallToolRequest, in writeMemoInput) (*mcp.CallToolResult, written, error) {
		return linted(svc, in.Store, func() (string, error) {
			return svc.WriteMemo(in.Store, in.Hash, MemoEdit{Slug: in.Memo, Pragmas: in.Pragmas, Annotations: in.Annotations, Instructions: in.Instructions,
				BeforeMemo: in.BeforeMemo, AfterMemo: in.AfterMemo})
		})
	})
	mcp.AddTool(s, &mcp.Tool{
		Name:        "delete_memo",
		Description: "Removes a memo from a store file, every entry of it. " + edits + " " + lints,
	}, func(_ context.Context, _ *mcp.CallToolRequest, in deleteMemoInput) (*mcp.CallToolResult, written, error) {
		return linted(svc, in.Store, func() (string, error) { return svc.DeleteMemo(in.Store, in.Hash, in.Memo) })
	})
	mcp.AddTool(s, &mcp.Tool{
		Name:        "set_store",
		Description: "Sets sections of a store file to the items given, as show gives them: a section left out stays as it is, an empty one is removed. Lines that stay keep their bytes. " + edits + " " + lints,
	}, func(_ context.Context, _ *mcp.CallToolRequest, in setStoreInput) (*mcp.CallToolResult, written, error) {
		return linted(svc, in.Store, func() (string, error) {
			return svc.SetStore(in.Store, in.Hash, StoreEdit{Properties: in.Properties, Imports: in.Imports, Types: in.Types, Docs: in.Docs, Static: in.Static})
		})
	})
	mcp.AddTool(s, &mcp.Tool{
		Name:        "create_store",
		Description: "Creates a new store file with no memos, next to the config file or in the directory given, and never replaces one. It doesn't change the config. When the config already loads the file (a glob that matches it), the result says so and the other edits reach it at once; otherwise the user adds the entry the result gives to the config's stores list. When the config doesn't exist yet, the result gives the whole file for the user to create.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, in createStoreInput) (*mcp.CallToolResult, Created, error) {
		c, err := svc.CreateStore(in.File, in.Name, in.Description, in.Dir)
		return nil, c, err
	})
	return s
}

// ServeMCP serves NewMCP over stdio until the client disconnects.
func ServeMCP(ctx context.Context, svc Service) error {
	return NewMCP(svc).Run(ctx, &mcp.StdioTransport{})
}
