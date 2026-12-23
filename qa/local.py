from common import *

rows = []
for name, patch in [
    ("Arithmetic", "+1 answer = 6 * 7"),
    ("Simple function", "+1 def total(x, y):\n+2     return x + y"),
]:
    cfg = dict(
        provider="openai_compat",
        baseUrl="http://127.0.0.1:11434/v1",
        model=os.environ["WATCHTOWER_QA_MODEL"],
        patch=patch + "\n",
        lines=[1, 2] if "function" in name else [1],
    )
    t = time.monotonic()
    r = sp.run(
        [BIN, "review-ai"],
        input=json.dumps(cfg),
        text=True,
        capture_output=True,
        timeout=155,
    )
    check(
        rows,
        name + " • Ollama local benign patch",
        r.returncode == 0 and json.loads(r.stdout) == [],
        f"{time.monotonic()-t:.1f}s " + (r.stderr or r.stdout)[:500],
    )
    save("live-local", rows)
