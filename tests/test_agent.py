import json
from types import SimpleNamespace
from unittest.mock import Mock
import pytest
from agent.config import Settings
from agent.main import Agent
from agent.tools import ToolRegistry


@pytest.fixture
def settings(tmp_path):
    return Settings(base_url="http://mock-gateway/v1", api_key="test-key", model="default", max_iterations=3, workspace=str(tmp_path))


def test_simple_chat_uses_litellm_and_alias(settings):
    client = Mock()
    client.chat.completions.create.return_value = SimpleNamespace(choices=[SimpleNamespace(message=SimpleNamespace(content="hello", tool_calls=None))])
    assert Agent(settings, client=client).run("hi", "coder") == "hello"
    assert client.chat.completions.create.call_args.kwargs["model"] == "coder"


def test_tool_loop(settings):
    call = SimpleNamespace(id="call1", function=SimpleNamespace(name="read_file", arguments=json.dumps({"path": "note.txt"})))
    first = SimpleNamespace(choices=[SimpleNamespace(message=SimpleNamespace(content=None, tool_calls=[call], model_dump=lambda: {"role": "assistant", "tool_calls": []}))])
    final = SimpleNamespace(choices=[SimpleNamespace(message=SimpleNamespace(content="read it", tool_calls=None))])
    client = Mock()
    client.chat.completions.create.side_effect = [first, final]
    agent = Agent(settings, client=client)
    (agent.tools.root / "note.txt").write_text("contents", encoding="utf-8")
    assert agent.run("read note") == "read it"
    assert client.chat.completions.create.call_count == 2
    assert client.chat.completions.create.call_args_list[1].kwargs["messages"][-1]["content"] == "contents"


def test_streaming(settings):
    chunk = SimpleNamespace(choices=[SimpleNamespace(delta=SimpleNamespace(content="hello"))])
    client = Mock()
    client.chat.completions.create.return_value = [chunk]
    assert list(Agent(settings, client=client).stream("hi", "reasoning")) == ["hello"]
    assert client.chat.completions.create.call_args.kwargs["model"] == "reasoning"


def test_workspace_escape_rejected(tmp_path):
    registry = ToolRegistry(str(tmp_path))
    with pytest.raises(ValueError, match="outside workspace"):
        registry.call("read_file", {"path": "../secret"})


def test_shell_allowlist(settings):
    with pytest.raises(ValueError, match="allowlisted"):
        ToolRegistry(settings.workspace).call("run_shell", {"command": "rm -rf /"})


def test_write_and_edit_workspace_files(settings):
    tools = ToolRegistry(settings.workspace)
    tools.call("write_file", {"path": "src/sample.py", "content": "value = 1\n"})
    tools.call("edit_file", {"path": "src/sample.py", "old_text": "1", "new_text": "2"})
    assert (tools.root / "src/sample.py").read_text(encoding="utf-8") == "value = 2\n"


def test_edit_cannot_escape_workspace(settings):
    with pytest.raises(ValueError, match="outside workspace"):
        ToolRegistry(settings.workspace).call("write_file", {"path": "../outside", "content": "no"})


def test_search_files_finds_source_line(settings):
    root = ToolRegistry(settings.workspace).root
    (root / "example.py").write_text("needle = True\n", encoding="utf-8")
    results = json.loads(ToolRegistry(settings.workspace).call("search_files", {"query": "needle"}))
    assert results[0]["path"] == "example.py"
    assert results[0]["line"] == 1


def test_workspace_can_be_overridden(settings, tmp_path):
    other = tmp_path / "second-project"
    other.mkdir()
    client = Mock()
    agent = Agent(settings, client=client, workspace=str(other))
    assert agent.tools.root == other.resolve()
