/*
 * spec/memo.md Types, `path`; Notifications 3.
 *
 * A path is a root (`/` or `~`) and a sequence of elements. On Windows
 * a drive is a root too, which the model leaves out: it behaves as `/`
 * does. The home directory is `/home/u`. `path`: "A leading `~` denotes the home
 * directory ... Before matching, the implementation replaces the
 * leading `~` of every `path` value in a filter or notification, as
 * read (Filters), with the home directory".
 *
 * Path globs here are a literal path, optionally followed by a trailing
 * `/**`. `path`: "A trailing `/**` matches the directory itself (`/`
 * for `/**`, `C:/` for `C:/**`) and everything inside it, at any
 * depth." A pattern is an
 * `=` or a `!=` constraint on `path`.
 */
// RENDER: Home=home/ U=u/ Src=src/
// HIDE: Elem Home U Src Root Slash Tilde
module paths

abstract sig Elem {}
one sig Home, U, Src extends Elem {}
abstract sig Root {}
one sig Slash, Tilde extends Root {}

sig Path { root: one Root, els: seq Elem }

fun homeDir: seq Elem { 0 -> Home + 1 -> U }

// The expansion of a `~` root, as a root and elements.
fun expRoot[r: Root]: Root { Slash }
fun expEls[r: Root, e: seq Elem]: seq Elem { r = Tilde implies homeDir.append[e] else e }

sig Pattern { proot: one Root, pels: seq Elem, starStar: lone Pattern, neg: lone Pattern }
fact { all g: Pattern | g.starStar in g and g.neg in g }

// An expanded pattern matches an expanded path.
pred matchesExp[g: Pattern, p: Path] {
  let gel = expEls[g.proot, g.pels], pel = expEls[p.root, p.els] |
    some g.starStar implies (#pel >= #gel and pel.subseq[0, sub[#gel, 1]] = gel)
    else pel = gel
}
// Covers 4: `=` holds when the value matches, `!=` when it doesn't.
pred satisfied[g: Pattern, p: Path] { some g.neg implies not matchesExp[g, p] else matchesExp[g, p] }

// A path that is the same after expansion, whichever form it was given
// in, satisfies the same constraints.
assert formsAgree {
  all g: Pattern, p, q: Path |
    (expEls[p.root, p.els] = expEls[q.root, q.els]) implies (satisfied[g, p] iff satisfied[g, q])
}
check formsAgree for 3 but 5 seq

// `/**` and `/home/**` match every path under the home directory, given
// as `~/...` or as `/home/u/...`. Without the expansion both would miss
// a notification rewritten to `~`.
assert globAboveHomeSeesHome {
  all g: Pattern, p: Path |
    (some g.starStar and no g.neg and g.proot = Slash
     and #g.pels < #homeDir and g.pels = homeDir.subseq[0, sub[#g.pels, 1]]
     and (p.root = Tilde or (#p.els >= 2 and p.els.subseq[0, 1] = homeDir)))
    implies satisfied[g, p]
}
check globAboveHomeSeesHome for 3 but 5 seq

// `path`: "A trailing `/**` matches the directory itself (`/` for
// `/**`, `C:/` for `C:/**`)".
assert starStarMatchesItself {
  all g: Pattern, p: Path |
    (some g.starStar and p.root = g.proot and p.els = g.pels) implies matchesExp[g, p]
}
check starStarMatchesItself for 3 but 5 seq

// `path`: with the problem `home`, "a filter with a `path` value
// starting with `~` covers and overlaps no notification. A notification
// attribute with such a value is malformed", so it is omitted
// (Notifications 3) and no constraint on `path` holds (Covers 4). What is satisfied then
// is a subset of what is satisfied with the home directory known, `!=`
// included.
pred satisfiedBroken[g: Pattern, p: Path] {
  g.proot = Slash and p.root = Slash and satisfied[g, p]
}
assert brokenHomeOnlyRemoves {
  all g: Pattern, p: Path | satisfiedBroken[g, p] implies satisfied[g, p]
}
check brokenHomeOnlyRemoves for 3 but 5 seq

// The instance the old rewrite got wrong: `/**` against `~/src`.
run starStarSeesTilde {
  some g: Pattern, p: Path |
    some g.starStar and no g.neg and g.proot = Slash and no g.pels
    and p.root = Tilde and some p.els and satisfied[g, p]
} for 3 but 5 seq
