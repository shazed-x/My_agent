"""Minimal custom AI agent client with tool calling connected to your GPU server."""

import json
import os
import subprocess
from openai import OpenAI

BASE_URL = os.getenv("GPU_AGENT_BASE_URL", "http://127.0.0.1:4000/v1")
API_KEY = os.getenv("GPU_AGENT_API_KEY", "changeme")
MODEL = os.getenv("GPU_AGENT_MODEL", "default")

client = OpenAI(base_url=BASE_URL, api_key=API_KEY)

TOOLS = [
    {
        "type": "function",
        "function": {
            "name": "run_readonly_cmd",
            "description": "Run a safe read-only shell command to inspect system or workspace state.",
            "parameters": {
                "type": "object",
                "properties": {
                    "command": {
                        "type": "string",
                        "description": "Allowed commands: ls, pwd, date, nvidia-smi",
                    }
                },
                "required": ["command"],
            },
        },
    }
]


def run_readonly_cmd(command: str) -> str:
    allowed_prefixes = ("ls", "pwd", "date", "nvidia-smi")
    if not command.strip().startswith(allowed_prefixes):
        return "Blocked: only ls, pwd, date, or nvidia-smi are allowed in this starter."
    res = subprocess.run(command, shell=True, capture_output=True, text=True, timeout=10)
    return res.stdout or res.stderr


def run_agent(prompt: str) -> str:
    messages = [
        {"role": "system", "content": "You are a concise, helpful engineering agent."},
        {"role": "user", "content": prompt},
    ]
    for _ in range(5):
        resp = client.chat.completions.create(
            model=MODEL,
            messages=messages,
            tools=TOOLS,
            temperature=0.2,
        )
        msg = resp.choices[0].message
        if not msg.tool_calls:
            return msg.content or ""

        messages.append(msg)
        for tc in msg.tool_calls:
            args = json.loads(tc.function.arguments or "{}")
            output = run_readonly_cmd(args.get("command", ""))
            messages.append(
                {"role": "tool", "tool_call_id": tc.id, "content": output}
            )
    return "Max tool iterations reached."


if __name__ == "__main__":
    print(run_agent("Check the current date and available GPUs, then summarize."))
