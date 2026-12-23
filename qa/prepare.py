from common import *

d = Path("vscode-project")
if not d.exists():
    d.mkdir()
    git(d, "init", "-q")
    write(d / "sample.py", "torch.load(path)\n")
    write(d / ".gitignore", ".vscode/\n")
    git(d, "add", ".")
    git(d, "commit", "-qm", "Initial test commit")
write(d / "sample.py", "torch.load(path)\n")
write(
    d / ".vscode/settings.json",
    json.dumps(
        {
            "sentinel.enabled": True,
            "sentinel.ai.provider": "openai_compat",
            "sentinel.ai.baseUrl": "http://127.0.0.1:1/v1",
            "sentinel.ai.model": "mock",
            "sentinel.ai.deepScan": "manual",
        }
    ),
)
