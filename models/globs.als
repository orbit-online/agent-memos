// spec/memo.md Types, `string` and `path`: globs.
//
// Strings: bytes by class (`a`, `g`, `o`); a pattern is literal bytes,
// `*` and `?`. Paths: element by element, after the root; a pattern
// element is a literal element, `*` (any one element: "A special `*` or
// `?` matches as in a `string` value but never matches `/`") or `**`
// (an element that is exactly `**`: "A trailing `/**` matches the
// directory itself ... and everything inside it, at any depth. `/**/`
// matches zero or more directories."). "Any other `**` is two `*`",
// which inside an element matches as `*` does, so it needs no token of
// its own.
//
// Matching is the usual dynamic programme: `m` holds (i, j) when the
// first i pattern tokens match the first j bytes or elements.
// RENDER: GA=a GG=g GO=o Star=* Q=? E1=x/ E2=y/ PStar=*/ PDStar=**/
// HIDE: Sym Byte GA GG GO Tok Star Q PSym El E1 E2 PTok PStar PDStar
module globs

abstract sig Sym {}
abstract sig Byte extends Sym {}
one sig GA, GG, GO extends Byte {}
abstract sig Tok extends Sym {}
one sig Star, Q extends Tok {}

sig SG { pat: seq Sym, val: seq Byte, m: Int -> Int }
fact stringMatching {
  all g: SG | all i: Int, j: Int |
    (i -> j in g.m) iff (
      i >= 0 and i <= #g.pat and j >= 0 and j <= #g.val and (
        (i = 0 and j = 0)
        or (i > 0 and g.pat[sub[i, 1]] = Star and some k: Int | k >= 0 and k <= j and sub[i, 1] -> k in g.m)
        or (i > 0 and j > 0 and g.pat[sub[i, 1]] != Star and sub[i, 1] -> sub[j, 1] in g.m
            and g.pat[sub[i, 1]] in Q + g.val[sub[j, 1]])))
}
pred matches[g: SG] { let a = #g.pat, b = #g.val | a -> b in g.m }


// Types: "A glob always matches the whole value: `go*` doesn't match
// `ago`".
assert goStarNotAgo {
  all g: SG | (g.pat = 0 -> GG + 1 -> GO + 2 -> Star and g.val = 0 -> GA + 1 -> GG + 2 -> GO) implies not matches[g]
}
check goStarNotAgo for 2 but 4 seq, 5 int

// `string`: "A special `*` matches any sequence of bytes, the empty one
// included", so `a*` is prefix, `*a` suffix, `*a*` substring and `*`
// any.
assert prefix {
  all g: SG, b: Byte | g.pat = 0 -> b + 1 -> Star implies (matches[g] iff (some g.val and g.val[0] = b))
}
check prefix for 2 but 4 seq, 5 int
assert suffix {
  all g: SG, b: Byte | g.pat = 0 -> Star + 1 -> b implies (matches[g] iff (some g.val and g.val.last = b))
}
check suffix for 2 but 4 seq, 5 int
assert substring {
  all g: SG, b: Byte | g.pat = 0 -> Star + 1 -> b + 2 -> Star implies (matches[g] iff b in g.val.elems)
}
check substring for 2 but 4 seq, 5 int
assert anyValue {
  all g: SG | g.pat = 0 -> Star implies matches[g]
}
check anyValue for 2 but 4 seq, 5 int
// `string`: "a special `?` matches one byte."
assert questionIsOneByte {
  all g: SG | g.pat = 0 -> Q implies (matches[g] iff #g.val = 1)
}
check questionIsOneByte for 2 but 4 seq, 5 int

// ---------------------------------------------------------------------
// Paths, after the root.

abstract sig PSym {}
abstract sig El extends PSym {}
one sig E1, E2 extends El {}
abstract sig PTok extends PSym {}
one sig PStar, PDStar extends PTok {}

sig PG { ppat: seq PSym, pval: seq El, pm: Int -> Int }
fact pathMatching {
  all g: PG | all i: Int, j: Int |
    (i -> j in g.pm) iff (
      i >= 0 and i <= #g.ppat and j >= 0 and j <= #g.pval and (
        (i = 0 and j = 0)
        or (i > 0 and g.ppat[sub[i, 1]] = PDStar and some k: Int | k >= 0 and k <= j and sub[i, 1] -> k in g.pm)
        or (i > 0 and j > 0 and g.ppat[sub[i, 1]] != PDStar and sub[i, 1] -> sub[j, 1] in g.pm
            and g.ppat[sub[i, 1]] in PStar + g.pval[sub[j, 1]])))
}
pred pmatches[g: PG] { let a = #g.ppat, b = #g.pval | a -> b in g.pm }

// `path`: "A trailing `/**` matches the directory itself (`/` for
// `/**`, `C:/` for `C:/**`) and everything inside it, at any depth."
assert trailingStarStar {
  all g: PG, e: El | g.ppat = 0 -> e + 1 -> PDStar implies
    (pmatches[g] iff (some g.pval and g.pval[0] = e))
}
check trailingStarStar for 2 but 4 seq, 5 int
assert rootStarStar {
  all g: PG | g.ppat = 0 -> PDStar implies pmatches[g]
}
check rootStarStar for 2 but 4 seq, 5 int
// `path`: "`/**/` matches zero or more directories."
assert middleStarStar {
  all g: PG, e: El | g.ppat = 0 -> PDStar + 1 -> e implies
    (pmatches[g] iff (some g.pval and g.pval.last = e))
}
check middleStarStar for 2 but 4 seq, 5 int
// `path`: "A special `*` ... never matches `/`": one element exactly.
assert starIsOneElement {
  all g: PG | g.ppat = 0 -> PStar implies (pmatches[g] iff #g.pval = 1)
}
check starIsOneElement for 2 but 4 seq, 5 int
// `/**/**` reads two ways (a `/**/` then `**`, or `/**` then `/**`); at
// element level both are two `**` elements, and match what `/**` does.
assert doubleStarStar {
  all g, h: PG | (g.ppat = 0 -> PDStar + 1 -> PDStar and h.ppat = 0 -> PDStar and g.pval = h.pval)
    implies (pmatches[g] iff pmatches[h])
}
check doubleStarStar for 2 but 4 seq, 5 int

// The matching facts are satisfiable: a glob matches a non-empty value,
// and another doesn't.
pred someStringMatch { some g, h: SG | matches[g] and not matches[h] and some g.val and some h.val }
run someStringMatch for 2 but 4 seq, 5 int expect 1
pred somePathMatch { some g, h: PG | pmatches[g] and not pmatches[h] and #g.pval > 1 }
run somePathMatch for 2 but 4 seq, 5 int expect 1
