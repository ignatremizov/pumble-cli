#!/usr/bin/env python3
"""
Check whether the published Pumble addon API appears to support file transfer.

This script does two things:
1. Fetches the published API docs page and inspects the embedded OpenAPI spec.
2. Optionally probes a small set of candidate file endpoints using safe, non-mutating
   methods (`OPTIONS`, `HEAD`, `GET`) to see whether anything file-shaped exists
   outside the published schema.

It deliberately avoids authenticated POST/PUT mutations.
"""

from __future__ import annotations

import argparse
import json
import re
import sys
import urllib.error
import urllib.parse
import urllib.request
from html import unescape
from typing import Any


DEFAULT_BASE_URL = "https://pumble-api-keys.addons.marketplace.cake.com"
DEFAULT_DOCS_PATH = "/api-docs"

FILE_KEYWORDS = (
    "file",
    "files",
    "attachment",
    "attachments",
    "upload",
    "download",
    "multipart",
    "binary",
    "filename",
    "contenttype",
    "mimetype",
    "fileid",
    "fileurl",
    "downloadurl",
)

CANDIDATE_ENDPOINTS = (
    "/uploadFile",
    "/downloadFile",
    "/files",
    "/file",
    "/attachments",
    "/attachment",
    "/download",
    "/upload",
    "/messageFile",
    "/messageAttachment",
)


def fetch_text(url: str, headers: dict[str, str] | None = None) -> tuple[int, str]:
    req = urllib.request.Request(url, headers=headers or {})
    with urllib.request.urlopen(req, timeout=20) as resp:
        body = resp.read().decode("utf-8", errors="replace")
        return resp.status, body


def request_method(
    url: str,
    method: str,
    headers: dict[str, str] | None = None,
) -> tuple[int | None, str]:
    req = urllib.request.Request(url, method=method, headers=headers or {})
    try:
        with urllib.request.urlopen(req, timeout=20) as resp:
            return resp.status, resp.headers.get("Allow", "")
    except urllib.error.HTTPError as exc:
        return exc.code, exc.headers.get("Allow", "")
    except Exception as exc:  # pragma: no cover - defensive
        return None, str(exc)


def extract_balanced_braces(text: str, start_index: int) -> str | None:
    depth = 0
    in_string = False
    escaped = False
    begin = -1

    for idx in range(start_index, len(text)):
        ch = text[idx]

        if begin == -1:
            if ch == "{":
                begin = idx
                depth = 1
            continue

        if in_string:
            if escaped:
                escaped = False
            elif ch == "\\":
                escaped = True
            elif ch == '"':
                in_string = False
            continue

        if ch == '"':
            in_string = True
        elif ch == "{":
            depth += 1
        elif ch == "}":
            depth -= 1
            if depth == 0:
                return text[begin : idx + 1]

    return None


def extract_spec_from_scalar_html(html: str) -> dict[str, Any] | None:
    marker = "Scalar.createApiReference"
    marker_index = html.find(marker)
    if marker_index == -1:
        return None

    config_blob = extract_balanced_braces(html, marker_index)
    if not config_blob:
        return None

    try:
        config = json.loads(unescape(config_blob))
    except json.JSONDecodeError:
        return None

    spec = config.get("spec", {}).get("content")
    return spec if isinstance(spec, dict) else None


def collect_keyword_hits(spec: dict[str, Any]) -> list[str]:
    hits: list[str] = []
    lowered_keywords = tuple(k.lower() for k in FILE_KEYWORDS)

    def walk(node: Any, path: str) -> None:
        if isinstance(node, dict):
            for key, value in node.items():
                key_l = str(key).lower()
                if any(word in key_l for word in lowered_keywords):
                    hits.append(f"{path}/{key}")
                walk(value, f"{path}/{key}")
        elif isinstance(node, list):
            for idx, item in enumerate(node):
                walk(item, f"{path}[{idx}]")
        elif isinstance(node, str):
            text = node.lower()
            if any(word in text for word in lowered_keywords):
                short = node.strip().replace("\n", " ")
                hits.append(f"{path} = {short[:140]}")

    walk(spec, "")
    # Deduplicate while preserving order
    seen: set[str] = set()
    deduped: list[str] = []
    for hit in hits:
        if hit not in seen:
            seen.add(hit)
            deduped.append(hit)
    return deduped


def summarize_paths(spec: dict[str, Any]) -> dict[str, dict[str, Any]]:
    return spec.get("paths", {})


def path_has_transfer_contract(path: str, methods: dict[str, Any]) -> bool:
    path_l = path.lower()
    if any(
        token in path_l
        for token in ("upload", "download", "/file", "/files", "/attachment", "/attachments")
    ):
        return True

    blob = json.dumps(methods).lower()
    return any(
        token in blob
        for token in (
            "multipart/form-data",
            '"format": "binary"',
            '"format":"binary"',
            "content-disposition",
            "downloadurl",
            "fileurl",
            "presigned",
        )
    )


def split_file_signals(paths: dict[str, dict[str, Any]]) -> tuple[list[str], list[str]]:
    transfer_paths: list[str] = []
    metadata_paths: list[str] = []
    for path, methods in paths.items():
        blob = json.dumps(methods).lower()
        if path_has_transfer_contract(path, methods):
            transfer_paths.append(path)
        elif any(word in blob for word in ("files", "attachments")):
            metadata_paths.append(path)
    return transfer_paths, metadata_paths


def probe_candidates(base_url: str, api_key: str | None) -> list[dict[str, Any]]:
    headers = {}
    if api_key:
        headers["ApiKey"] = api_key

    results: list[dict[str, Any]] = []
    for endpoint in CANDIDATE_ENDPOINTS:
        url = urllib.parse.urljoin(base_url, endpoint)
        entry: dict[str, Any] = {"endpoint": endpoint}
        for method in ("OPTIONS", "HEAD", "GET"):
            status, allow = request_method(url, method, headers=headers)
            entry[method] = {"status": status, "allow": allow}
        results.append(entry)
    return results


def main() -> int:
    parser = argparse.ArgumentParser(
        description="Inspect the published Pumble addon API docs for file transfer support."
    )
    parser.add_argument("--base-url", default=DEFAULT_BASE_URL)
    parser.add_argument("--docs-path", default=DEFAULT_DOCS_PATH)
    parser.add_argument(
        "--probe-candidates",
        action="store_true",
        help="Probe a small set of likely file endpoints with safe non-mutating methods.",
    )
    parser.add_argument(
        "--api-key",
        default="",
        help="Optional Pumble API key to include in probe requests.",
    )
    parser.add_argument(
        "--json",
        action="store_true",
        help="Print machine-readable JSON instead of a human summary.",
    )
    args = parser.parse_args()

    docs_url = urllib.parse.urljoin(args.base_url, args.docs_path)

    try:
        status, html = fetch_text(docs_url)
    except Exception as exc:
        print(f"Failed to fetch docs from {docs_url}: {exc}", file=sys.stderr)
        return 2

    spec = extract_spec_from_scalar_html(html)
    if spec is None:
        print("Failed to extract embedded OpenAPI spec from docs page.", file=sys.stderr)
        return 2

    paths = summarize_paths(spec)
    transfer_paths, metadata_paths = split_file_signals(paths)
    keyword_hits = collect_keyword_hits(spec)

    report: dict[str, Any] = {
        "docs_url": docs_url,
        "docs_http_status": status,
        "path_count": len(paths),
        "published_paths": sorted(paths.keys()),
        "file_transfer_paths": transfer_paths,
        "file_metadata_paths": metadata_paths,
        "file_keyword_hits": keyword_hits[:80],
        "file_transfer_contract_found": bool(transfer_paths),
        "notes": [
            "This check only inspects the published docs plus optional safe endpoint probes.",
            "No mutating requests are sent.",
            "Message payloads can expose file metadata without exposing upload/download endpoints.",
            "Absence of transfer paths here is strong evidence the file-transfer contract is undocumented or unavailable, not absolute proof.",
        ],
    }

    if args.probe_candidates:
        report["candidate_probes"] = probe_candidates(args.base_url, args.api_key or None)

    if args.json:
        print(json.dumps(report, indent=2, sort_keys=False))
        return 0

    print(f"Docs URL: {report['docs_url']}")
    print(f"HTTP status: {report['docs_http_status']}")
    print(f"Published path count: {report['path_count']}")
    print()

    if transfer_paths:
        print("Published file-transfer API paths found:")
        for path in transfer_paths:
            print(f"- {path}")
    else:
        print("Published file-transfer API paths found: none")

    print()
    print("Published paths that expose file metadata in examples/responses:")
    if metadata_paths:
        for path in metadata_paths:
            print(f"- {path}")
    else:
        print("- none")

    print()
    print("Notable file-related keyword hits in the published spec:")
    if report["file_keyword_hits"]:
        for hit in report["file_keyword_hits"][:20]:
            print(f"- {hit}")
        if len(report["file_keyword_hits"]) > 20:
            print(f"- ... and {len(report['file_keyword_hits']) - 20} more")
    else:
        print("- none")

    if args.probe_candidates:
        print()
        print("Candidate endpoint probes:")
        for probe in report["candidate_probes"]:
            endpoint = probe["endpoint"]
            print(f"- {endpoint}")
            for method in ("OPTIONS", "HEAD", "GET"):
                result = probe[method]
                suffix = f", allow={result['allow']}" if result["allow"] else ""
                print(f"  {method}: {result['status']}{suffix}")

    print()
    if transfer_paths:
        print("Conclusion: the published addon docs appear to expose an explicit file-transfer contract.")
    else:
        print(
            "Conclusion: no explicit file-transfer endpoint contract was found in the published addon docs."
        )
    print("Use `--json` for machine-readable output.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
