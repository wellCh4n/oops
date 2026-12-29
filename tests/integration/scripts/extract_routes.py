#!/usr/bin/env python3
"""Extract the API route table from the Go chi router (internal/transport/httpapi/router.go).

The suite's coverage check needs to know what the full surface *is*, and the
only authority on that is the source. Parsing router.go keeps the inventory
honest: add a route and the coverage test starts failing until a scenario
exercises it.

    python3 tests/integration/scripts/extract_routes.py > tests/integration/routes.json
"""

from __future__ import annotations

import json
import re
import sys
from pathlib import Path

ROUTER_FILE = Path("internal/transport/httpapi/router.go")

# Endpoints the UI never calls over plain HTTP, or that cannot be driven from a
# test without a browser redirect or a live upgrade handshake.
EXCLUDED = {
    "/api/auth/external/{provider}/redirect",
    "/api/auth/external/{provider}/callback",
    "/api/namespaces/{namespace}/applications/{name}/pods/{pod}/terminal",
    "/api/sandbox/instances/{sandboxId}/terminal",
}

FUNC_RE = re.compile(r"func\s+\([^)]+\)\s+(\w+)\s*\(([^)]*)\)\s*\{")
BASE_RE = re.compile(r'base\s*:=\s*(.+)')
ROUTE_RE = re.compile(r'r\.(Get|Post|Put|Delete|Patch)\(\s*([^,]+),')
STRING_LIT_RE = re.compile(r'"([^"]*)"')


def normalise(path: str) -> str:
    return re.sub(r"\{[^}]+\}", "{}", path)


def eval_path_expr(expr: str, base_val: str | None) -> str | None:
    expr = expr.strip()
    if expr == "base":
        return base_val
    if expr.startswith("base+"):
        m = STRING_LIT_RE.search(expr[5:])
        if m and base_val is not None:
            return base_val + m.group(1)
    if expr.startswith('prefix+'):
        m = STRING_LIT_RE.search(expr[7:])
        if m:
            return "/api" + m.group(1)
    m = STRING_LIT_RE.fullmatch(expr)
    if m:
        return m.group(1)
    return None


def extract(router_path: Path) -> list[dict]:
    source = router_path.read_text(encoding="utf-8")
    routes: list[dict] = []

    # Split into function bodies cleanly by finding top-level func definitions.
    lines = source.splitlines()
    current_func = "NewRouter"
    current_base: str | None = None
    in_openapi_only_branch = False
    skip_func = False

    for line in lines:
        m_func = FUNC_RE.match(line.strip())
        if m_func:
            current_func = m_func.group(1)
            current_base = None
            in_openapi_only_branch = False
            skip_func = current_func == "mountOpenAPI"
            continue

        if skip_func:
            continue

        stripped = line.strip()
        if stripped.startswith("if openAPI {"):
            in_openapi_only_branch = True
            continue
        if in_openapi_only_branch and stripped.startswith("} else {"):
            in_openapi_only_branch = False
            continue
        if in_openapi_only_branch and stripped == "}":
            in_openapi_only_branch = False
            continue
        if in_openapi_only_branch:
            continue

        m_base = BASE_RE.match(stripped)
        if m_base:
            rhs = m_base.group(1).strip()
            if rhs.startswith("prefix"):
                rhs = rhs.replace("prefix", '"/api"', 1)
            parts = STRING_LIT_RE.findall(rhs)
            if parts:
                current_base = "".join(parts)
            continue

        m_route = ROUTE_RE.search(stripped)
        if m_route:
            verb = m_route.group(1).upper()
            path = eval_path_expr(m_route.group(2), current_base)
            if not path or not path.startswith("/api"):
                continue
            if path in EXCLUDED:
                continue
            routes.append({
                "method": verb,
                "path": path,
                "key": f"{verb} {normalise(path)}",
                "controller": current_func,
            })

    unique: dict[str, dict] = {}
    for route in routes:
        unique.setdefault(route["key"], route)
    return sorted(unique.values(), key=lambda item: item["key"])


def main() -> int:
    path = Path(sys.argv[1]) if len(sys.argv) > 1 else ROUTER_FILE
    if not path.exists():
        print(f"no router at {path}; run from the repository root", file=sys.stderr)
        return 1
    routes = extract(path)
    json.dump(routes, sys.stdout, indent=2)
    sys.stdout.write("\n")
    print(f"{len(routes)} routes", file=sys.stderr)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
