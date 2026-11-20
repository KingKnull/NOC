#!/usr/bin/env python3
"""Advisory Go syntax check (the sandbox has no Go toolchain).

This is NOT a substitute for `go build`/`go vet`; it parses each file with the
tree-sitter Go grammar and reports ERROR/MISSING nodes.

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
