"""Small, scoped tool registry for agent function calls."""
import json
from pathlib import Path
import shlex
import subprocess
from typing import Any
from urllib.parse import urlparse
from urllib.request import Request, urlopen


class ToolRegistry:
    def __init__(self, workspace: str, allowed_commands: tuple[str, ...] = ("pwd", "ls", "cat", "python", "python3", "pytest", "ruff", "git", "npm", "node", "cargo", "go", "make"), timeout: int = 120):
        self.root = Path(workspace).resolve()
        self.allowed = frozenset(allowed_commands)
        self.timeout = timeout
        self.schemas = [
            self._schema("read_file", "Read a UTF-8 text file inside the configured workspace.", {"path": {"type": "string"}}, ["path"]),
            self._schema("write_file", "Create or replace a UTF-8 text file inside the configured workspace. Parent directories are created as needed.", {"path": {"type": "string"}, "content": {"type": "string"}}, ["path", "content"]),
            self._schema("edit_file", "Replace one exact text occurrence in a workspace file. Set replace_all to true to replace every occurrence.", {"path": {"type": "string"}, "old_text": {"type": "string"}, "new_text": {"type": "string"}, "replace_all": {"type": "boolean"}}, ["path", "old_text", "new_text"]),
            self._schema("list_files", "List names inside a directory in the configured workspace.", {"path": {"type": "string"}}, []),
            self._schema("search_files", "Search workspace text files for a literal string, skipping hidden and common generated folders.", {"query": {"type": "string"}, "path": {"type": "string"}}, ["query"]),
            self._schema("run_shell", "Run a command in the laptop workspace without a shell. Command executable must be allowlisted; timeout is enforced.", {"command": {"type": "string"}}, ["command"]),
            self._schema("http_fetch", "Fetch a URL over HTTP or HTTPS and return at most 20 KB.", {"url": {"type": "string", "format": "uri"}}, ["url"]),
        ]

    @staticmethod
    def _schema(name: str, description: str, properties: dict[str, Any], required: list[str]) -> dict[str, Any]:
        return {"type": "function", "function": {"name": name, "description": description, "parameters": {"type": "object", "properties": properties, "required": required, "additionalProperties": False}}}

    def _path(self, value: str) -> Path:
        path = (self.root / value).resolve()
        if not path.is_relative_to(self.root):
            raise ValueError("path is outside workspace")
        return path

    def call(self, name: str, args: dict[str, Any]) -> str:
        if name == "read_file":
            return self._path(args["path"]).read_text(encoding="utf-8")[:20000]
        if name == "write_file":
            path = self._path(args["path"])
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(args["content"], encoding="utf-8")
            return json.dumps({"written": str(path.relative_to(self.root)), "bytes": path.stat().st_size})
        if name == "edit_file":
            path = self._path(args["path"])
            old = args["old_text"]
            if not old:
                raise ValueError("old_text cannot be empty")
            text = path.read_text(encoding="utf-8")
            if old not in text:
                raise ValueError("old_text was not found")
            updated = text.replace(old, args["new_text"]) if args.get("replace_all") else text.replace(old, args["new_text"], 1)
            path.write_text(updated, encoding="utf-8")
            return json.dumps({"edited": str(path.relative_to(self.root))})
        if name == "list_files":
            path = self._path(args.get("path", "."))
            if not path.is_dir():
                raise ValueError("path is not a directory")
            return json.dumps(sorted(p.name for p in path.iterdir())[:500])
        if name == "search_files":
            query = args["query"]
            if not query:
                raise ValueError("query cannot be empty")
            base = self._path(args.get("path", "."))
            ignored = {".git", ".venv", "venv", "node_modules", "__pycache__", "dist", "build"}
            matches = []
            for path in base.rglob("*"):
                if not path.is_file() or any(part.startswith(".") or part in ignored for part in path.relative_to(base).parts):
                    continue
                try:
                    for line_no, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
                        if query in line:
                            matches.append({"path": str(path.relative_to(self.root)), "line": line_no, "text": line[:500]})
                            if len(matches) >= 100:
                                return json.dumps(matches)
                except (UnicodeError, OSError):
                    continue
            return json.dumps(matches)
        if name == "run_shell":
            parts = shlex.split(args["command"])
            if not parts or Path(parts[0]).name not in self.allowed:
                raise ValueError("command is not allowlisted")
            result = subprocess.run(parts, cwd=self.root, capture_output=True, text=True, timeout=self.timeout, check=False, shell=False)
            return json.dumps({"returncode": result.returncode, "stdout": result.stdout[-10000:], "stderr": result.stderr[-5000:]})
        if name == "http_fetch":
            url = args["url"]
            if urlparse(url).scheme not in {"http", "https"}:
                raise ValueError("only HTTP(S) URLs are allowed")
            with urlopen(Request(url, headers={"User-Agent": "gpu-agent/1.0"}), timeout=self.timeout) as response:
                return response.read(20000).decode("utf-8", errors="replace")
        raise ValueError(f"unknown tool: {name}")
