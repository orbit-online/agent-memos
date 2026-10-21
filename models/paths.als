/*
 * spec/query-language.md Notifications 5, Types (paths), Globs (paths).
 *
 * A path is a root (`/` or `~`) and a sequence of elements. Elements are
 * atoms, so "at an element boundary" (Notifications 5) holds by
 * construction. The home directory is `/home/u`.
 *
 * Path globs here are a literal path, optionally followed by a trailing
 * `/**`: "A trailing `/**` matches the directory itself (`/` for `/**`)
 * and everything inside it, at any depth."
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
pred under[p: Path, h: seq Elem] {
  p.root = Slash and #p.els >= #h and p.els.subseq[0, sub[#h, 1]] = h
}

// Notifications 5: "A path value under the home directory ... is written
// with `~` before matching (`/home/u/src` becomes `~/src`, `/home/u`
// becomes `~`)."
pred rewritten[p, q: Path] {
  under[p, homeDir] implies (q.root = Tilde and q.els = p.els.subseq[#homeDir, sub[#p.els, 1]])
  else (q.root = p.root and q.els = p.els)
}

sig Pattern { proot: one Root, pels: seq Elem, starStar: lone Pattern }
fact { all g: Pattern | g.starStar in g }
pred matches[g: Pattern, p: Path] {
  g.proot = p.root
  some g.starStar implies (#p.els >= #g.pels and p.els.subseq[0, sub[#g.pels, 1]] = g.pels)
  else p.els = g.pels
}

// Types: "A filter path value under that home directory and written
// without `~` therefore never equals a notification's path value."
assert literalUnderHomeNeverMatches {
  all g: Pattern, p, q: Path |
    (no g.starStar and g.proot = Slash and #g.pels >= 2 and g.pels.subseq[0, 1] = homeDir
     and rewritten[p, q]) implies not matches[g, q]
}
check literalUnderHomeNeverMatches for 3 but 4 seq

// Globs: "A trailing `/**` matches the directory itself (`/` for `/**`)".
assert starStarMatchesItself {
  all g: Pattern, p: Path | (some g.starStar and p.root = g.proot and p.els = g.pels) implies matches[g, p]
}
check starStarMatchesItself for 3 but 4 seq

// Not a claim of the spec: what an author writing `path=/**` or
// `path=/home/**` expects. The Types sentence above speaks only of values
// under the home directory, so it doesn't say that a glob over one of
// the home directory's ancestors misses every path under it.
// KNOWN: `/**` matches `/home/u/src` as written, and nothing after
// Notifications 5 rewrites it to `~/src`.
assert globAboveHomeSeesHome {
  all g: Pattern, p, q: Path |
    (some g.starStar and g.proot = Slash
     and #g.pels < #homeDir and g.pels = homeDir.subseq[0, sub[#g.pels, 1]]
     and matches[g, p] and rewritten[p, q]) implies matches[g, q]
}
check globAboveHomeSeesHome for 3 but 4 seq expect 1
