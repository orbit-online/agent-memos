package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orbit-online/agent-memos/transport"
)

const testStore = "-- store/properties --\nversion=1.0\nname=a.memo\n" +
	"-- store/types --\ntopic=string\nactivity=string\n" +
	"-- go/pragmas --\nfilter=topic=go activity=coding\n-- go/instructions --\nWrap errors. See `memo:get:topic=style`.\n" +
	"-- style/pragmas --\nfilter=topic=style\n-- style/instructions --\nShort lines.\n"

const port = 4242

type fixture struct {
	t    *testing.T
	h    http.Handler
	path string
}

func newFixture(t *testing.T) fixture {
	path := filepath.Join(t.TempDir(), "a.memo")
	if err := os.WriteFile(path, []byte(testStore), 0o640); err != nil {
		t.Fatal(err)
	}
	return fixture{t, Handler(transport.New(transport.Setup{Stores: []string{path}}), "tok", port), path}
}

// do sends a request as the page does, with headers changed by set.
func (f fixture) do(method, target, body string, set map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.Host = "127.0.0.1:4242"
	r.Header.Set(TokenHeader, "tok")
	r.Header.Set("Content-Type", "application/json")
	for k, v := range set {
		if k == "Host" {
			r.Host = v
		} else {
			r.Header.Set(k, v)
		}
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	return w
}

func (f fixture) json(w *httptest.ResponseRecorder, v any) {
	f.t.Helper()
	if w.Code != http.StatusOK {
		f.t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	if err := json.Unmarshal(w.Body.Bytes(), v); err != nil {
		f.t.Fatal(err)
	}
}

func TestGuards(t *testing.T) {
	f := newFixture(t)
	for _, c := range []struct {
		name   string
		method string
		path   string
		set    map[string]string
		code   int
	}{
		{"no token", "GET", "/api/state", map[string]string{TokenHeader: ""}, http.StatusForbidden},
		{"wrong token", "GET", "/api/state", map[string]string{TokenHeader: "nope"}, http.StatusForbidden},
		{"rebound host", "GET", "/api/state", map[string]string{"Host": "evil.example:4242"}, http.StatusMisdirectedRequest},
		{"other port", "GET", "/", map[string]string{"Host": "127.0.0.1:1"}, http.StatusMisdirectedRequest},
		{"cross-site edit", "POST", "/api/delete", map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		{"page without token", "GET", "/", map[string]string{TokenHeader: ""}, http.StatusOK},
		{"localhost", "GET", "/api/hashes", map[string]string{"Host": "localhost:4242"}, http.StatusOK},
	} {
		if w := f.do(c.method, c.path, "{}", c.set); w.Code != c.code {
			t.Errorf("%s: status %d, want %d", c.name, w.Code, c.code)
		}
	}
	if csp := f.do("GET", "/", "", nil).Header().Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") {
		t.Errorf("CSP %q", csp)
	}
}

func TestGetBlocks(t *testing.T) {
	f := newFixture(t)
	var a Answer
	f.json(f.do("GET", "/api/get?n=topic%3Dgo+activity%3Dcoding", "", nil), &a)
	if len(a.Blocks) != 1 || a.Blocks[0].Slug != "go" || a.Blocks[0].Store != f.path || a.Blocks[0].Scope != "topic=go activity=coding" {
		t.Fatalf("blocks %+v", a.Blocks)
	}
	if !strings.Contains(a.Answer, a.Blocks[0].Text) {
		t.Errorf("block text %q not in answer %q", a.Blocks[0].Text, a.Answer)
	}
	ls := a.Blocks[0].Lookups
	if len(ls) != 1 || ls[0].Arg != "topic=style" || len(ls[0].Targets) != 1 || ls[0].Targets[0].Slug != "style" ||
		a.Blocks[0].Text[ls[0].Start:ls[0].End] != "`memo:get:topic=style`" {
		t.Errorf("lookups %+v", ls)
	}
}

func TestExplain(t *testing.T) {
	f := newFixture(t)
	var ex Explanation
	f.json(f.do("GET", "/api/explain?n=topic%3Dgo+activity%3Dreview&store="+f.path+"&slug=go", "", nil), &ex)
	if ex.Present || len(ex.Filters) != 1 || ex.Filters[0].Covers {
		t.Fatalf("explanation %+v", ex)
	}
	cs := ex.Filters[0].Checks
	if len(cs) != 2 || !cs[0].Holds || cs[1].Holds || cs[1].Name != "activity" || len(cs[1].Have) != 1 || cs[1].Have[0] != "review" {
		t.Errorf("checks %+v", cs)
	}
}

func TestState(t *testing.T) {
	f := newFixture(t)
	var st State
	f.json(f.do("GET", "/api/state", "", nil), &st)
	if len(st.Stores) != 1 || len(st.Stores[0].Memos) != 2 {
		t.Fatalf("stores %+v", st.Stores)
	}
	var topic *Name
	for i := range st.Names {
		if st.Names[i].Name == "topic" {
			topic = &st.Names[i]
		}
	}
	if topic == nil || len(topic.Values) != 2 || topic.Values[0].Uses != 1 {
		t.Errorf("topic %+v", topic)
	}
}

// A memo the config disables is absent and says so.
func TestStateConfigDisabled(t *testing.T) {
	f := newFixture(t)
	f.h = Handler(transport.New(transport.Setup{Stores: []string{f.path}, Disable: map[string][]string{f.path: {"st*"}}}), "tok", port)
	var st State
	f.json(f.do("GET", "/api/state", "", nil), &st)
	g, style := st.Stores[0].Memos[0], st.Stores[0].Memos[1]
	if g.Absent || g.ConfigDisabled || !style.Absent || !style.Disabled || !style.ConfigDisabled {
		t.Errorf("memos %+v", st.Stores[0].Memos)
	}
}

func TestEdit(t *testing.T) {
	f := newFixture(t)
	edit := func(hash string) *httptest.ResponseRecorder {
		b, _ := json.Marshal(map[string]any{"store": f.path, "hash": hash, "memo": "go",
			"pragmas": []transport.Item{{Key: "filter", Value: "topic=go"}}, "instructions": "Wrap errors with %w."})
		return f.do("POST", "/api/memo", string(b), nil)
	}
	if w := edit(""); w.Code != http.StatusBadRequest {
		t.Errorf("no hash: status %d", w.Code)
	}
	if w := edit("stale"); w.Code != http.StatusConflict {
		t.Errorf("stale hash: status %d", w.Code)
	}
	var sh transport.Shown
	f.json(f.do("GET", "/api/memo?store="+f.path, "", nil), &sh)
	var out map[string]string
	f.json(edit(sh.Hash), &out)
	src, _ := os.ReadFile(f.path)
	if !strings.Contains(string(src), "Wrap errors with %w.") || out["hash"] != transport.Hash(src) {
		t.Errorf("file after edit:\n%s", src)
	}
	if w := f.do("POST", "/api/memo", "{}", map[string]string{"Content-Type": "text/plain"}); w.Code != http.StatusUnsupportedMediaType {
		t.Errorf("form post: status %d", w.Code)
	}
}

// Warnings name their memo, and = constraints their values, so the page
// can filter both by the notification's values.
func TestStateNamesMemos(t *testing.T) {
	f := newFixture(t)
	var st State
	f.json(f.do("GET", "/api/state", "", nil), &st)
	if len(st.Warnings) == 0 {
		t.Fatal("no warnings")
	}
	for _, w := range st.Warnings {
		if w.Name == "undocumented" && w.Slug != "go" && w.Slug != "style" {
			t.Errorf("%s: slug %q", w.Detail, w.Slug)
		}
	}
	if v := st.Stores[0].Memos[0].Filters[0][0].Values; len(v) != 1 || v[0] != "go" {
		t.Errorf("values %q", v)
	}
}
