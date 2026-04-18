#!/usr/bin/env python3
"""
Prototype uploader for Pumble channel messages using the local web session.

Flow:
1. Read the live access token from the Pumble desktop app local storage,
   with Firefox local storage as a fallback.
2. Resolve a channel name to channelId via the addon API, or accept --channel-id.
3. Request an upload token from api-ga.pumble.com.
4. Upload the file bytes to files.pumble.com.
5. Finalize the uploaded file.
6. Create a draft and send the message with the uploaded file attached.
"""

from __future__ import annotations

import argparse
import json
import mimetypes
import os
import secrets
import shutil
import sqlite3
import sys
import tempfile
import time
from pathlib import Path
from typing import Any

try:
    import requests
except ImportError as exc:  # pragma: no cover - dependency guard
    raise SystemExit("missing dependency: requests") from exc

try:
    import plyvel
except ImportError:  # pragma: no cover - optional fallback
    plyvel = None

try:
    import snappy
except ImportError as exc:  # pragma: no cover - dependency guard
    raise SystemExit("missing dependency: python-snappy") from exc


DEFAULT_FIREFOX_LOCAL_STORAGE_DB = (
    Path.home()
    / "snap"
    / "firefox"
    / "common"
    / ".mozilla"
    / "firefox"
    / "wy364bk5.default"
    / "storage"
    / "default"
    / "https+++app.pumble.com"
    / "ls"
    / "data.sqlite"
)
DEFAULT_ELECTRON_LEVELDB_DIR = (
    Path.home() / ".config" / "pumble-desktop" / "Local Storage" / "leveldb"
)
DEFAULT_ADDON_API_BASE = "https://pumble-api-keys.addons.marketplace.cake.com"
DEFAULT_WEB_API_BASE = "https://api-ga.pumble.com"
DEFAULT_FILES_API_BASE = "https://files.pumble.com"
DEFAULT_APP_VERSION = "web/2.7.0"
DEFAULT_WORKSPACE_ID = "67a9d633ceb64d55058dbe7b"
DEFAULT_WORKSPACE_USER_ID = "67a9d633ceb64d55058dbe7c"


def load_firefox_session_state(storage_db: Path) -> dict[str, Any]:
    if not storage_db.exists():
        raise FileNotFoundError(f"Firefox local storage DB not found: {storage_db}")

    with tempfile.TemporaryDirectory(prefix="pumble-ls-") as tmpdir:
        tmp_db = Path(tmpdir) / "data.sqlite"
        shutil.copy2(storage_db, tmp_db)
        conn = sqlite3.connect(f"file:{tmp_db}?mode=ro", uri=True)
        try:
            rows = conn.execute("select value from data").fetchall()
        finally:
            conn.close()

    state: dict[str, Any] = {}
    for (value,) in rows:
        try:
            decoded = snappy.decompress(value).decode("utf-8")
            payload = json.loads(decoded)
        except Exception:
            continue
        if isinstance(payload, dict):
            state.update(payload)
    return state


def load_electron_session_state(leveldb_dir: Path) -> dict[str, Any]:
    if plyvel is None:
        raise RuntimeError("missing dependency: plyvel")
    if not leveldb_dir.exists():
        raise FileNotFoundError(f"Electron LevelDB not found: {leveldb_dir}")

    with tempfile.TemporaryDirectory(prefix="pumble-leveldb-") as tmpdir:
        tmp_dir = Path(tmpdir) / "leveldb"
        shutil.copytree(leveldb_dir, tmp_dir)
        db = plyvel.DB(str(tmp_dir), create_if_missing=False)
        try:
            state: dict[str, Any] = {}
            for key, value in db:
                key_s = key.decode("utf-8", "replace")
                if not (
                    key_s.startswith("_https://app-desktop.pumble.com")
                    and ("persist:pmbl-root" in key_s or "wspace_" in key_s)
                ):
                    continue
                text = value[1:]
                if len(text) % 2 == 1:
                    text = text[:-1]
                try:
                    payload = json.loads(text.decode("utf-16-le"))
                except Exception:
                    continue
                if isinstance(payload, dict):
                    state.update(payload)
        finally:
            db.close()
    return state


def load_session_state(electron_leveldb: Path | None, firefox_storage_db: Path | None) -> tuple[dict[str, Any], str]:
    errors: list[str] = []

    if electron_leveldb:
        try:
            state = load_electron_session_state(electron_leveldb)
            if state.get("token"):
                return state, "electron"
            errors.append("electron storage did not contain token")
        except Exception as exc:
            errors.append(f"electron storage failed: {exc}")

    if firefox_storage_db:
        try:
            state = load_firefox_session_state(firefox_storage_db)
            if state.get("token"):
                return state, "firefox"
            errors.append("firefox storage did not contain token")
        except Exception as exc:
            errors.append(f"firefox storage failed: {exc}")

    raise RuntimeError("; ".join(errors) or "no session storage sources configured")


def object_id() -> str:
    return secrets.token_hex(12)


def resolve_channel_id(api_key: str, channel: str) -> str:
    resp = requests.get(
        f"{DEFAULT_ADDON_API_BASE}/getChannel",
        params={"channel": channel},
        headers={"ApiKey": api_key},
        timeout=30,
    )
    resp.raise_for_status()
    payload = resp.json()
    channel_obj = payload.get("channel") if isinstance(payload, dict) else None
    channel_id = channel_obj.get("id") if isinstance(channel_obj, dict) else None
    if not channel_id:
        raise RuntimeError(f"failed to resolve channel id for {channel!r}")
    return channel_id


def rich_text_blocks(text: str) -> list[dict[str, Any]]:
    return [
        {
            "type": "rich_text",
            "elements": [
                {
                    "type": "rich_text_section",
                    "elements": [{"type": "text", "text": text}],
                }
            ],
        }
    ]


def main() -> int:
    parser = argparse.ArgumentParser(
        description="Upload a file to a Pumble channel using the local web session."
    )
    parser.add_argument("--file", required=True, help="Path to the file to upload.")
    parser.add_argument("--message", required=True, help="Message text to send.")
    parser.add_argument("--channel", help="Channel name to resolve via addon API.")
    parser.add_argument("--channel-id", help="Channel id. Skips addon API lookup.")
    parser.add_argument(
        "--workspace-id",
        default=DEFAULT_WORKSPACE_ID,
        help=f"Workspace id (default: {DEFAULT_WORKSPACE_ID})",
    )
    parser.add_argument(
        "--workspace-user-id",
        default=DEFAULT_WORKSPACE_USER_ID,
        help=f"Workspace user id (default: {DEFAULT_WORKSPACE_USER_ID})",
    )
    parser.add_argument(
        "--electron-leveldb",
        default=str(DEFAULT_ELECTRON_LEVELDB_DIR),
        help=f"Electron local storage LevelDB dir (default: {DEFAULT_ELECTRON_LEVELDB_DIR})",
    )
    parser.add_argument(
        "--firefox-storage-db",
        default=str(DEFAULT_FIREFOX_LOCAL_STORAGE_DB),
        help=f"Firefox local storage DB fallback (default: {DEFAULT_FIREFOX_LOCAL_STORAGE_DB})",
    )
    parser.add_argument(
        "--app-version",
        default=DEFAULT_APP_VERSION,
        help=f"App version header (default: {DEFAULT_APP_VERSION})",
    )
    parser.add_argument("--json", action="store_true", help="Print JSON output.")
    args = parser.parse_args()

    if not args.channel and not args.channel_id:
        parser.error("one of --channel or --channel-id is required")

    file_path = Path(args.file)
    if not file_path.exists():
        raise SystemExit(f"file not found: {file_path}")

    if args.channel_id:
        channel_id = args.channel_id
        channel_name = None
    else:
        api_key = os.environ.get("PUMBLE_API_KEY")
        env_path = Path(".env")
        if not api_key and env_path.exists():
            for line in env_path.read_text().splitlines():
                if line.startswith("PUMBLE_API_KEY="):
                    api_key = line.partition("=")[2].strip()
                    break
        if not api_key:
            raise SystemExit("PUMBLE_API_KEY is required in .env for --channel resolution")
        channel_id = resolve_channel_id(api_key, args.channel)
        channel_name = args.channel

    session_state, token_source = load_session_state(
        Path(args.electron_leveldb) if args.electron_leveldb else None,
        Path(args.firefox_storage_db) if args.firefox_storage_db else None,
    )
    access_token = session_state.get("token")
    if not access_token:
        raise SystemExit("failed to extract token from local web-session storage")

    web_headers = {
        "AuthToken": access_token,
        "appVersion": args.app_version,
        "Origin": "https://app.pumble.com",
        "Referer": "https://app.pumble.com/",
        "Accept": "application/json, text/plain, */*",
    }

    session = requests.Session()

    upload_token_resp = session.post(
        (
            f"{DEFAULT_WEB_API_BASE}/workspaces/{args.workspace_id}"
            f"/workspaceUsers/{args.workspace_user_id}/files/getUploadToken"
        ),
        json={"filename": file_path.name, "length": file_path.stat().st_size},
        headers={**web_headers, "Content-Type": "application/json"},
        timeout=30,
    )
    upload_token_resp.raise_for_status()
    upload_token = upload_token_resp.json()["token"]

    content_type = mimetypes.guess_type(file_path.name)[0] or "application/octet-stream"

    with file_path.open("rb") as fh:
        upload_resp = session.post(
            f"{DEFAULT_FILES_API_BASE}/upload/files",
            files={"file": (file_path.name, fh, content_type)},
            headers={**web_headers, "AuthToken": upload_token},
            timeout=60,
        )
    upload_resp.raise_for_status()
    uploaded = upload_resp.json()

    finalize_resp = session.post(
        (
            f"{DEFAULT_WEB_API_BASE}/workspaces/{args.workspace_id}"
            f"/workspaceUsers/{args.workspace_user_id}/files/completeUpload"
        ),
        json={
            "original": uploaded["original"],
            "thumbs": uploaded.get("thumbs", []),
            "signature": uploaded.get("signature"),
        },
        headers={**web_headers, "Content-Type": "application/json"},
        timeout=30,
    )
    finalize_resp.raise_for_status()
    file_obj = finalize_resp.json()

    draft_local_id = object_id()
    message_local_id = object_id()
    blocks = rich_text_blocks(args.message)
    now_ms = int(time.time() * 1000)

    draft_resp = session.post(
        (
            f"{DEFAULT_WEB_API_BASE}/workspaces/{args.workspace_id}"
            f"/workspaceUsers/{args.workspace_user_id}/drafts"
        ),
        json={
            "text": args.message,
            "blocks": blocks,
            "files": [file_obj["id"]],
            "destination": {"channelId": channel_id, "users": []},
            "alsoSendToChannel": False,
            "localDraftId": draft_local_id,
            "quoteId": None,
            "lastUpdate": now_ms,
        },
        headers={**web_headers, "Content-Type": "application/json"},
        timeout=30,
    )
    draft_resp.raise_for_status()
    draft = draft_resp.json()

    send_resp = session.post(
        (
            f"{DEFAULT_WEB_API_BASE}/workspaces/{args.workspace_id}"
            f"/channels/{channel_id}/workspaceUsers/{args.workspace_user_id}/messages"
        ),
        json={
            "text": args.message,
            "blocks": blocks,
            "files": [file_obj["id"]],
            "pLocalId": message_local_id,
            "retryNum": 0,
            "draftId": draft["id"],
            "localDraftId": draft["localId"],
            "quoteId": None,
        },
        headers={**web_headers, "Content-Type": "application/json"},
        timeout=30,
    )
    send_resp.raise_for_status()
    message = send_resp.json()

    report = {
        "channel": channel_name,
        "channel_id": channel_id,
        "workspace_id": args.workspace_id,
        "workspace_user_id": args.workspace_user_id,
        "token_source": token_source,
        "message_id": message["id"],
        "message_text": message["text"],
        "file_id": file_obj["id"],
        "file_name": file_obj["name"],
        "file_path": file_obj["path"],
    }

    if args.json:
        print(json.dumps(report, indent=2))
    else:
        print(f"Channel ID: {report['channel_id']}")
        print(f"Token Source: {report['token_source']}")
        print(f"Message ID: {report['message_id']}")
        print(f"File ID: {report['file_id']}")
        print(f"File Name: {report['file_name']}")
        print(f"File URL: {report['file_path']}")

    return 0


if __name__ == "__main__":
    raise SystemExit(main())
