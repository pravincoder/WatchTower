from common import *
import http.server, threading

rows = []
patch = "@@ line 2 @@\n-    return 0\n+2     return tax + price\n"
requests = []


class Mock(http.server.BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_POST(self):
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        requests.append((body, self.headers.get("Authorization"), self.path))
        model = body["model"]
        status = int(model) if model.isnumeric() else 200
        self.send_response(status)
        self.end_headers()
        msg = {
            "normal": '[{"line":2,"message":"Check missing tax."}]',
            "wrong": '[{"line":400,"message":"Unrelated"}]',
            "duplicate": '[{"line":2,"message":"test"},{"line":2,"message":"test"}]',
            "invalid": "not json",
            "clean": "[]",
        }.get(model, "placeholder-secret")
        self.wfile.write(
            json.dumps({"choices": [{"message": {"content": msg}}]}).encode()
        )


srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Mock)
threading.Thread(target=srv.serve_forever, daemon=True).start()


def run(model, provider="openai_compat", url=None, key="placeholder-secret", env=None):
    data = dict(
        model=model,
        provider=provider,
        apiKey=key,
        baseUrl=url or f"http://127.0.0.1:{srv.server_port}/v1",
        patch=patch,
        lines=[2],
    )
    return sp.run(
        [BIN, "review-ai"],
        input=json.dumps(data),
        text=True,
        capture_output=True,
        env=dict(
            env or os.environ,
            HTTPS_PROXY="http://127.0.0.1:1",
            NO_PROXY="127.0.0.1,localhost",
        ),
        timeout=150,
    )


r = run("normal")
check(rows, "Selected patch only", requests[0][0]["messages"][1]["content"] == patch)
check(
    rows,
    "Bearer authentication and endpoint",
    requests[0][1:] == ("Bearer placeholder-secret", "/v1/chat/completions"),
)
check(rows, "Valid AI note", r.returncode == 0 and json.loads(r.stdout)[0]["Line"] == 2)
for model, count in [("clean", 0), ("duplicate", 1)]:
    r = run(model)
    check(rows, model, len(json.loads(r.stdout)) == count, r.stdout)
for code, msg in [
    ("invalid", "valid review"),
    ("wrong", "matched"),
    ("401", "API key"),
    ("403", "permission"),
    ("404", "model ID"),
    ("429", "quota"),
    ("503", "availability"),
]:
    r = run(code)
    check(
        rows,
        "Mock " + code,
        bool(r.returncode) and msg in r.stderr and "placeholder-secret" not in r.stderr,
        r.stderr.strip(),
    )
for url in [
    "https://api.openai.com/v1",
    "https://api.groq.com/openai/v1",
    "https://openrouter.ai/api/v1",
]:
    r = run("test", url=url, key="")
    check(rows, "No key " + url, "needs an API key" in r.stderr, r.stderr.strip())
for name in ["claude", "codex", "gemini"]:
    env = dict(os.environ, PATH=str(ROOT / "mock-bin" / name))
    r = run("test", name + "-cli", env=dict(os.environ, PATH=str(ROOT / "empty-bin")))
    check(rows, "Missing " + name, "cannot find" in r.stderr, r.stderr.strip())
    f = Path("mock-bin") / name / name
    write(f, "#!/bin/sh\nprintf '[]'\n")
    f.chmod(0o700)
    r = run("test", name + "-cli", env=env)
    check(
        rows,
        "Simulated " + name + " invocation",
        r.returncode == 0 and json.loads(r.stdout) == [],
        r.stderr,
    )
r = run("test", url="http://127.0.0.1:1/v1", key="")
check(rows, "Offline provider", "cannot connect" in r.stderr, r.stderr.strip())
save("providers", rows)
srv.shutdown()
