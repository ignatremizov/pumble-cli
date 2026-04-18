#!/usr/bin/env python3
"""
Download or probe a Pumble file URL using auth cookies from the local desktop app.

Supports:
- direct file URL input
- resolving the latest file from a channel via the addon API
- HEAD-only probe
- byte-range probe
"""

from __future__ import annotations

import argparse
import json
import os
import shutil
import sqlite3
import sys
import tempfile
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path
from typing import Any


DEFAULT_COOKIE_DB = Path.home() / ".config" / "pumble-desktop" / "Cookies"
DEFAULT_API_BASE = "https://pumble-api-keys.addons.marketplace.cake.com"


def load_cookie_header(cookie_db: Path, host: str) -> str:
    if not cookie_db.exists():
        raise FileNotFoundError(f"cookie DB not found: {cookie_db}")

    # Chromium may keep the DB locked; copy to a temp file for stable reads.
    with tempfile.TemporaryDirectory(prefix="pumble-cookies-") as tmpdir:
        tmp_db = Path(tmpdir) / "Cookies"
        shutil.copy2(cookie_db, tmp_db)
        conn = sqlite3.connect(f"file:{tmp_db}?mode=ro", uri=True)
        try:
            rows = conn.execute(
                """
                select name, value, host_key
                from cookies
                where host_key = ? or host_key = ?
                order by length(host_key) desc, name asc
                """,
                (host, f".{host}"),
            ).fetchall()
        finally:
            conn.close()

    cookies = [f"{name}={value}" for name, value, _host_key in rows if value]
    if not cookies:
        raise RuntimeError(f"no plaintext cookies found for host: {host}")
    return "; ".join(cookies)


def http_request(
    url: str,
    method: str = "GET",
    headers: dict[str, str] | None = None,
) -> tuple[int, dict[str, str], bytes]:
    req = urllib.request.Request(url, method=method, headers=headers or {})
    try:
        with urllib.request.urlopen(req, timeout=30) as resp:
            return (
                resp.status,
                {k.lower(): v for k, v in resp.headers.items()},
                resp.read(),
            )
    except urllib.error.HTTPError as exc:
        return (
            exc.code,
            {k.lower(): v for k, v in exc.headers.items()},
            exc.read(),
        )


def find_latest_file_url(api_key: str, channel: str) -> tuple[str, dict[str, Any]]:
    url = f"{DEFAULT_API_BASE}/listMessages?channel={urllib.parse.quote(channel)}&limit=20"
    status, _headers, body = http_request(url, headers={"ApiKey": api_key})
    if status != 200:
        raise RuntimeError(f"listMessages failed with status {status}: {body[:500]!r}")

    payload = json.loads(body.decode("utf-8"))
    for message in reversed(payload.get("messages", [])):
        files = message.get("files") or []
        if files:
            return files[0]["path"], {"message": message, "file": files[0]}
    raise RuntimeError(f"no file-bearing messages found in channel: {channel}")


def main() -> int:
    parser = argparse.ArgumentParser(
        description="Probe or download a Pumble file URL using desktop-app cookies."
    )
    parser.add_argument("--url", help="Direct files.pumble.com URL to probe/download.")
    parser.add_argument(
        "--channel",
        help="Resolve the latest file from this channel using PUMBLE_API_KEY.",
    )
    parser.add_argument(
        "--cookie-db",
        default=str(DEFAULT_COOKIE_DB),
        help=f"Path to Chromium/Electron Cookies DB (default: {DEFAULT_COOKIE_DB})",
    )
    parser.add_argument(
        "--head-only",
        action="store_true",
        help="Only issue a HEAD request.",
    )
    parser.add_argument(
        "--range-probe",
        action="store_true",
        help="Issue GET with Range: bytes=0-0 to verify authenticated access cheaply.",
    )
    parser.add_argument(
        "--output",
        help="Write the downloaded file body to this path.",
    )
    parser.add_argument(
        "--json",
        action="store_true",
        help="Print machine-readable JSON.",
    )
    args = parser.parse_args()

    if not args.url and not args.channel:
        parser.error("one of --url or --channel is required")

    resolved: dict[str, Any] = {}
    if args.channel:
        api_key = os.environ.get("PUMBLE_API_KEY", "")
        if not api_key:
            print("PUMBLE_API_KEY is required for --channel resolution", file=sys.stderr)
            return 2
        file_url, meta = find_latest_file_url(api_key, args.channel)
        resolved["channel"] = args.channel
        resolved["latest_file"] = meta["file"]
        resolved["message_id"] = meta["message"]["id"]
        url = file_url
    else:
        url = args.url

    parsed = urllib.parse.urlparse(url)
    if not parsed.hostname:
        print(f"invalid URL: {url}", file=sys.stderr)
        return 2

    cookie_header = load_cookie_header(Path(args.cookie_db), parsed.hostname)
    headers = {"Cookie": cookie_header}

    if args.head_only:
        method = "HEAD"
    else:
        method = "GET"
        if args.range_probe:
            headers["Range"] = "bytes=0-0"

    status, response_headers, body = http_request(url, method=method, headers=headers)

    report = {
        "url": url,
        "host": parsed.hostname,
        "status": status,
        "content_type": response_headers.get("content-type"),
        "content_length": response_headers.get("content-length"),
        "content_disposition": response_headers.get("content-disposition"),
        "accept_ranges": response_headers.get("accept-ranges"),
        "used_head_only": args.head_only,
        "used_range_probe": bool(args.range_probe and not args.head_only),
        "resolved": resolved,
        "body_size": len(body),
    }

    if args.output and status in (200, 206) and not args.head_only:
        out = Path(args.output)
        out.write_bytes(body)
        report["saved_to"] = str(out)

    if args.json:
        print(json.dumps(report, indent=2))
    else:
        print(f"URL: {report['url']}")
        print(f"Status: {report['status']}")
        print(f"Content-Type: {report['content_type']}")
        print(f"Content-Length: {report['content_length']}")
        print(f"Content-Disposition: {report['content_disposition']}")
        print(f"Accept-Ranges: {report['accept_ranges']}")
        print(f"Body bytes read: {report['body_size']}")
        if resolved:
            print(f"Resolved from channel: {resolved.get('channel')}")
            print(f"Message ID: {resolved.get('message_id')}")
            latest = resolved.get("latest_file") or {}
            if latest:
                print(f"Resolved file name: {latest.get('name')}")
                print(f"Resolved file id: {latest.get('id')}")
        if "saved_to" in report:
            print(f"Saved to: {report['saved_to']}")

    return 0 if status in (200, 206) else 1


if __name__ == "__main__":
    raise SystemExit(main())
