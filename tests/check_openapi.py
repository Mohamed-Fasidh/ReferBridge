"""Check that documented OpenAPI operations exist in the current Go router.

This is intentionally a partial drift check, not an OpenAPI validator or a
runtime contract test. PyYAML is required for this local development check.
"""
from pathlib import Path
import re
import sys

import yaml

ROOT = Path(__file__).resolve().parents[1]
document = yaml.safe_load((ROOT / "docs" / "openapi.yaml").read_text(encoding="utf-8"))
source = "\n".join(
    path.read_text(encoding="utf-8")
    for path in sorted((ROOT / "backend").glob("*.go"))
    if not path.name.endswith("_test.go")
)
registered = {(method.lower(), path) for method, path in re.findall(
    r'HandleFunc\("(GET|POST|PUT|PATCH|DELETE) ([^" ]+)"', source
)}
assert document["openapi"] == "3.0.3"
operations = 0
for path, methods in document["paths"].items():
    for method, operation in methods.items():
        if (method, path) not in registered:
            sys.exit(f"Undetected documented route: {method.upper()} {path}")
        if "200" not in operation.get("responses", {}):
            sys.exit(f"Missing documented success: {method.upper()} {path}")
        operations += 1
print(f"{operations} documented operations matched router declarations; coverage and response contracts not validated")
