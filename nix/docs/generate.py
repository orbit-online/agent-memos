"""Assembles the docs directory of the agent-memos site.

Usage: generate.py SRC OUT

Copies SRC/docs to OUT, with the specs under OUT/spec, and fills in the
generated reference in the copied pages:

- `<!-- generated: problem -->` under a heading `` `NAME` `` becomes the
  rule and the omitted part of the problem NAME, from the problem tables
  of spec/memo.md (Store problems) and spec/encodings/txtar.md
  (Problems).
- `<!-- generated: schema POINTER -->` becomes the description at the
  JSON pointer POINTER of transport/config.schema.json.

The links of the pages are relative to docs/ in the repository, so that
they work on GitHub, and are rewritten to their place on the site
(`../spec/memo.md` becomes `spec/memo.md`). A fragment that is the GitHub
slug of a heading of the target becomes the mkdocs slug of that heading
(`#--store` becomes `#-store`).

The build fails when a problem of the tables, a key of the schema or an
embedded store of the schema has no heading, or a marker has no source.
"""

import glob
import json
import os
import posixpath
import re
import shutil
import sys

SPECS = {
    "spec/memo.md": "Store problems",
    "spec/encodings/txtar.md": "Problems",
}
SCHEMA = "transport/config.schema.json"
MARKER = re.compile(r"^<!-- generated: (problem|schema (\S+)) -->$")
HEADING = re.compile(r"^(#+) (.*?)\s*$")
LINK = re.compile(r"\]\(([^)\s]+)\)")


def fail(msg):
    print("generate.py: " + msg, file=sys.stderr)
    sys.exit(1)


def problems(src):
    """Returns {name: [(spec, section, rule, omitted)]} in table order."""
    out = {}
    for spec, section in SPECS.items():
        with open(os.path.join(src, spec), encoding="utf-8") as f:
            lines = f.read().splitlines()
        heading = next((i for i, l in enumerate(lines) if HEADING.match(l) and HEADING.match(l)[2] == section), None)
        if heading is None:
            fail(f"{spec} has no section {section}")
        rows, started = [], False
        for line in lines[heading + 1 :]:
            if line.startswith("|"):
                started = True
                rows.append(line)
            elif started or HEADING.match(line):
                break
        for row in rows[2:]:
            cells = [c.strip() for c in row.strip().strip("|").split(" | ")]
            if len(cells) != 3 or not re.fullmatch(r"`[a-z0-9-]+`", cells[0]):
                fail(f"{spec}: malformed problem row: {row}")
            anchor = section.lower().replace(" ", "-")
            out.setdefault(cells[0].strip("`"), []).append((spec, anchor, section, cells[1], cells[2]))
    return out


def anchors(path):
    """Returns {GitHub slug: mkdocs slug} of the headings of the page at path.

    The mkdocs slug is the one of the toc extension of python-markdown with
    its default slugify, with `_1`, `_2` for repeats. The GitHub slug covers
    what the pages have in headings (ASCII text and code spans): lowercase,
    drop all but word characters, spaces and hyphens, spaces to hyphens,
    `-1`, `-2` for repeats."""
    out, gh, mk, fence = {}, {}, set(), False
    with open(path, encoding="utf-8") as f:
        for line in f.read().splitlines():
            fence ^= line.lstrip().startswith("```")
            h = not fence and HEADING.match(line)
            if not h:
                continue
            text = h[2].replace("`", "")
            g = re.sub(r"[^\w -]", "", text.lower()).replace(" ", "-")
            gh[g] = gh.get(g, -1) + 1
            m = base = re.sub(r"[-\s]+", "-", re.sub(r"[^\w\s-]", "", text).strip().lower())
            n = 0
            while m in mk:
                n += 1
                m = f"{base}_{n}"
            mk.add(m)
            out[f"{g}-{gh[g]}" if gh[g] else g] = m
    return out


def relink(text, src, page, frags):
    """Rewrites the links of text, relative to src in the repository, to be
    relative to page on the site, with the fragments of frags."""

    def sub(m):
        href = m[1]
        if re.match(r"[a-z]+:", href):
            return m[0]
        path, _, frag = href.partition("#")
        target = posixpath.normpath(posixpath.join(posixpath.dirname(src), path)) if path else src
        target = target.removeprefix("docs/")
        frag = frags.get(target, {}).get(frag, frag)
        if target == page and not path:
            return "](#" + frag + ")"  # as PAGE#FRAG, mkdocs would write ./#FRAG
        rel = posixpath.relpath(target, posixpath.dirname(page) or ".")
        return "](" + rel + ("#" + frag if frag else "") + ")"

    return LINK.sub(sub, text)


def pointer(doc, ptr):
    for part in ptr.strip("/").split("/"):
        part = part.replace("~1", "/").replace("~0", "~")
        doc = doc[int(part)] if isinstance(doc, list) else doc.get(part)
        if doc is None:
            fail(f"{SCHEMA} has nothing at {ptr}")
    if not isinstance(doc, dict) or "description" not in doc:
        fail(f"{SCHEMA} has no description at {ptr}")
    return doc["description"]


def fill(page, lines, table, schema, frags, seen):
    out, name = [], None
    for line in lines:
        h = HEADING.match(line)
        if h:
            m = re.fullmatch(r"`([^`]+)`", h[2])
            name = m[1] if m else None
            seen.setdefault("headings", []).append((page, name))
        m = MARKER.match(line)
        if not m:
            out.append(relink(line, "docs/" + page, page, frags))
        elif m[1] == "problem":
            if name not in table:
                fail(f"{page}: no problem table has {name}")
            seen.setdefault("problems", set()).add(name)
            paras = []
            for spec, anchor, section, rule, omitted in table[name]:
                link = posixpath.relpath(spec, posixpath.dirname(page) or ".") + "#" + anchor
                paras.append(relink(rule, spec, page, frags))
                paras.append(f"**Omitted**: {relink(omitted, spec, page, frags)} ([{section}]({link}))")
            out.append("\n\n".join(paras))
        else:
            seen.setdefault("schema", set()).add(m[2])
            out.append(pointer(schema, m[2]))
    return out


def main():
    if len(sys.argv) != 3:
        fail("usage: generate.py SRC OUT")
    src, dst = sys.argv[1:]
    table = problems(src)
    with open(os.path.join(src, SCHEMA), encoding="utf-8") as f:
        schema = json.load(f)
    shutil.copytree(os.path.join(src, "docs"), dst)
    for spec in SPECS:
        os.makedirs(os.path.join(dst, posixpath.dirname(spec)), exist_ok=True)
        shutil.copy(os.path.join(src, spec), os.path.join(dst, spec))
    # From the copies before fill writes over them: every page has to be known.
    frags = {p: anchors(os.path.join(dst, p)) for p in glob.glob("**/*.md", root_dir=dst, recursive=True)}
    seen = {}
    for root, _, files in os.walk(os.path.join(src, "docs")):
        for f in sorted(files):
            if not f.endswith(".md"):
                continue
            page = posixpath.relpath(os.path.join(root, f), os.path.join(src, "docs"))
            with open(os.path.join(src, "docs", page), encoding="utf-8") as fh:
                lines = fh.read().splitlines()
            with open(os.path.join(dst, page), "w", encoding="utf-8") as fh:
                fh.write("\n".join(fill(page, lines, table, schema, frags, seen)) + "\n")
    if missing := sorted(set(table) - seen.get("problems", set())):
        fail("no heading with a problem marker for " + ", ".join(missing))
    keys = {"/properties/" + k for k in schema["properties"]}
    if missing := sorted(keys - seen.get("schema", set())):
        fail("no schema marker for " + ", ".join(missing))
    pattern = schema["properties"]["stores"]["items"]["anyOf"][0]["pattern"]
    embedded = re.fullmatch(r"\^embed:\(([a-z|]+)\)\$", pattern)[1].split("|")
    headed = {n for p, n in seen.get("headings", []) if p == "stores.md"}
    if missing := [n for n in embedded if "embed:" + n not in headed]:
        fail("stores.md has no heading for embed:" + ", embed:".join(missing))


main()
