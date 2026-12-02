package output

import (
	"strings"
	"testing"

	"github.com/orbit-online/agent-memos/internal/fixture"
)

// Go native fuzzing over a store and a lookup, seeded from
// conformance/output.yaml: an answer is never empty, ends in a line
// feed, and starts with its report lines or OK. A listing line has no
// empty comment and no continuation line follows it (Listings 4).
func FuzzAnswer(f *testing.F) {
	for _, c := range fixture.Load[outCase](f, "../conformance/output.yaml") {
		f.Add(strings.Join(c.Stores, "\x00"), c.Lookup)
	}
	f.Fuzz(func(t *testing.T, stores, lookup string) {
		if !strings.HasPrefix(lookup, "memo:get:") && lookup != "memo:list" && !strings.HasPrefix(lookup, "memo:list:") {
			return
		}
		answer := answerLookup(load(strings.Split(stores, "\x00"), env), env, lookup, nil, nil)
		if !strings.HasSuffix(answer, "\n") {
			t.Fatalf("answer doesn't end in a line feed: %q", answer)
		}
		first := strings.SplitN(answer, "\n", 2)[0]
		if first != "OK" && !strings.HasPrefix(first, "MALFORMED: ") && !strings.HasPrefix(first, "BROKEN: ") {
			t.Fatalf("answer starts with %q", first)
		}
		n := strings.TrimPrefix(lookup, "memo:list:")
		if _, body, ok := strings.Cut(answer, "\n\n"); ok && strings.HasPrefix(lookup, "memo:list") && !strings.ContainsAny(n, " \n#") {
			for _, l := range strings.Split(strings.TrimSuffix(body, "\n"), "\n") {
				// The first " # " starts the comment: spaces and # are
				// escaped before it. Documentation may end in " # ".
				if _, c, ok := strings.Cut(l, " # "); ok && c == "" || strings.HasPrefix(l, " ") {
					t.Fatalf("listing line %q", l)
				}
			}
		}
	})
}
