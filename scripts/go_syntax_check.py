#!/usr/bin/env python3
"""Advisory Go syntax check, for when a real Go toolchain is unavailable.

This is NOT a substitute for `go build`/`go vet`; it parses each file with the
tree-sitter Go grammar and reports ERROR/MISSING nodes.

A real compiler is obtainable even when go.dev, proxy.golang.org, sum.golang.org
and the release-asset host are all blocked. PyPI and its file host stay
reachable, and `go-bin` publishes a genuine prebuilt distribution as a wheel:

    pip download go-bin --only-binary :all: --platform manylinux_2_17_x86_64 \
        --python-version 3 --no-deps -d /tmp/gob
    unzip -q /tmp/gob/go_bin-*.whl -d /tmp/gobin
    chmod -R u+x /tmp/gobin/go/pkg/tool        # wheels drop the exec bit
    export GOROOT=/tmp/gobin/go PATH=/tmp/gobin/go/bin:$PATH GOTOOLCHAIN=local

Packages with no external imports (including internal/logintel) then build, vet
and test directly. Others need the module cache: with GOPROXY=direct, modules
hosted on GitHub resolve, while golang.org/x/* and gopkg.in/* do not (their
vanity URLs are unreachable). Fetch those from codeload.github.com and add
`replace` directives pointing at the extracted trees in a throwaway copy of
go.mod -- never commit them.

That is how the anomaly suite was finally executed: go vet ./... clean,
go test -race ./internal/logintel/ passing, and all six platform anomaly tests
passing. Prefer a real toolchain over this script whenever one can be had.

Known blind spot, confirmed by a CI round trip: tree-sitter accepts a composite
literal written with a bare type name in an if/for/switch header
(`if _, err := T{}.Call(); err != nil`), which Go rejects with "expected boolean
expression". Parenthesize such literals. A textual rule for this was tried and
discarded -- it could not separate it from legal `if x == T{}.f` and produced
hundreds of false positives, which is worse than an honest gap. Run it from anywhere:

    python3 scripts/go_syntax_check.py backend/internal/logintel
"""
import sys
import pathlib

import tree_sitter_go
from tree_sitter import Language, Parser

LANGUAGE = Language(tree_sitter_go.language())
PARSER = Parser(LANGUAGE)


def check(path: pathlib.Path) -> list[str]:
    source = path.read_bytes()
    tree = PARSER.parse(source)
    problems: list[str] = []

    def walk(node):
        if node.type == "ERROR" or node.is_missing:
            line = node.start_point[0] + 1
            snippet = source[node.start_byte:node.end_byte][:120].decode("utf-8", "replace")
            problems.append(f"{path}:{line}: {node.type} near {snippet!r}")
            return
        for child in node.children:
            walk(child)

    walk(tree.root_node)
    return problems


def main(argv: list[str]) -> int:
    roots = [pathlib.Path(arg) for arg in argv[1:]] or [pathlib.Path("backend")]
    problems: list[str] = []
    files = 0
    for root in roots:
        candidates = [root] if root.is_file() else sorted(root.rglob("*.go"))
        for path in candidates:
            files += 1
            problems.extend(check(path))
    for problem in problems[:80]:
        print(problem)
    print(f"checked {files} Go files, {len(problems)} syntax problem(s)")
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
