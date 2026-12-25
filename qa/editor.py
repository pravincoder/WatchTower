from common import *
import queue, threading, ast, http.server

rows = []
fixes = []
ai = []
p = sp.Popen(
    [BIN, "serve"],
    stdin=sp.PIPE,
    stdout=sp.PIPE,
    stderr=open("results/engine.log", "w"),
)
q = queue.Queue()


def read():
    while header := p.stdout.readline():
        size = int(header.split(b":")[1])
        while p.stdout.readline().strip():
            pass
        q.put(json.loads(p.stdout.read(size)))


threading.Thread(target=read, daemon=True).start()


def send(method, params={}, id=None):
    data = {"jsonrpc": "2.0", "method": method, "params": params}
    if id:
        data["id"] = id
    b = json.dumps(data).encode()
    p.stdin.write(b"Content-Length: %d\r\n\r\n" % len(b) + b)
    p.stdin.flush()


def wait(name, timeout=5, document=None):
    end = time.monotonic() + timeout
    while (left := end - time.monotonic()) > 0:
        m = q.get(timeout=left)
        if m.get("method") == name or (m.get("id") == name and "method" not in m):
            if document and m.get("params", {}).get("uri") != document:
                continue
            return m.get("result", m.get("params"))
    raise TimeoutError(name)


send("initialize", {}, 1)
check(rows, "Initialize", wait(1)["capabilities"]["codeActionProvider"])
send("initialized")


def uri(name):
    return (ROOT / "editor" / name).as_uri()


def openfile(name, src):
    write("editor/" + name, src)
    send(
        "textDocument/didOpen",
        {"textDocument": dict(uri=uri(name), languageId="python", version=1, text=src)},
    )
    return wait("textDocument/publishDiagnostics", document=uri(name))["diagnostics"]


def action(name, diag):
    send(
        "textDocument/codeAction",
        dict(
            textDocument={"uri": uri(name)},
            range=diag["range"],
            context={"diagnostics": [diag]},
        ),
        3,
    )
    return wait(3)


name = "demo 你好.py"
d = openfile(name, "pickle.loads(x)")
check(rows, "Unicode and space in file path", len(d) == 1 and d[0]["code"] == "SEC-002")
check(
    rows,
    "AI fix fallback for pickle",
    action(name, d[0])[0]["command"]["command"] == "sentinel.aiFix",
)
for v in range(2, 102):
    send(
        "textDocument/didChange",
        dict(
            textDocument=dict(uri=uri(name), version=v),
            contentChanges=[dict(text="pass" if v == 101 else "pickle.loads(x)")],
        ),
    )
check(
    rows,
    "100 edits clear stale diagnostics",
    not wait("textDocument/publishDiagnostics")["diagnostics"],
)
time.sleep(0.45)
check(rows, "Debounce emits one final result", q.empty())
send("textDocument/didClose", dict(textDocument=dict(uri=uri(name))))
check(
    rows,
    "Close reloads disk version",
    wait("textDocument/publishDiagnostics")["diagnostics"][0]["code"] == "SEC-002",
)
src = 'label="🙂"; pickle.loads(data)'
d = openfile("utf.py", src)
col = d[0]["range"]["start"]["character"]
check(rows, "UTF-16 editor column after emoji", col == 12, f"expected 12, got {col}")


def offset(src, point):
    lines = src.splitlines(keepends=True)
    i = point["line"]
    return len("".join(lines[:i])) + len(
        lines[i]
        .encode("utf-16-le")[: 2 * point["character"]]
        .decode("utf-16-le", errors="ignore")
    )


def fix(name, src, rule, required):
    d = openfile(name, src)
    diag = next((i for i in d if i["code"] == rule), None)
    if not diag:
        return check(fixes, name, False, "no diagnostic")
    actions = action(name, diag) or []
    edits = [
        edit
        for entry in actions
        for edit in entry.get("edit", {}).get("changes", {}).get(uri(name), [])
    ]
    if name == ".env":
        return check(fixes, "Do not insert Python into .env", not edits, edits)
    out = src
    for e in sorted(
        edits, key=lambda x: offset(src, x["range"]["start"]), reverse=True
    ):
        out = (
            out[: offset(src, e["range"]["start"])]
            + e["newText"]
            + out[offset(src, e["range"]["end"]) :]
        )
    write("fixed/" + name, out)
    try:
        compile(out, name, "exec")
        ok = all(s in out for s in required) and bool(edits)
        why = "valid syntax and required names" if ok else "missing import or edit"
    except SyntaxError as e:
        ok = False
        why = e.msg
    check(fixes, name, ok, why + " | " + out[:165])


fix("secret.py", 'import os\nkey="sk-DUMMY"', "SEC-001", ["os.environ", "import os"])
fix("secret_no_import.py", 'key="sk-DUMMY"', "SEC-001", ["os.environ", "import os"])
fix(
    "utf_secret.py",
    'import os\nlabel="🙂"; key="sk-DUMMY"',
    "SEC-001",
    ["key=os.environ"],
)
git("editor", "init", "-q")
write("editor/.gitignore", "!.env\n")
fix(".env", "KEY=dummy", "SEC-001", [])
fix(
    "torch_basic.py",
    "import torch\nmodel=torch.load(path)",
    "SEC-002",
    ["weights_only=True"],
)
fix(
    "torch_false.py",
    "import torch\nmodel=torch.load(path, weights_only=False)",
    "SEC-002",
    ["weights_only=True"],
)
fix(
    "torch_trailing.py",
    "import torch\nmodel=torch.load(\n    path,\n)",
    "SEC-002",
    ["weights_only=True"],
)
fix(
    "predict.py",
    "import torch\ndef predict(model,x):\n    return model(x)",
    "ML-002",
    ["@torch.inference_mode()", "import torch"],
)
fix(
    "class_predict.py",
    "import torch\nclass Net:\n    def predict(self,x):\n        return self.model(x)",
    "ML-002",
    ["    @torch.inference_mode()"],
)
save("quickfix", fixes)
requests = []


class Mock(http.server.BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_POST(self):
        data = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        requests.append(data)
        self.send_response(200)
        self.end_headers()
        text = (
            "json.loads(data)"
            if "fixed" in data["messages"][0]["content"]
            else '[{"line":1,"severity":"WARN","rule_id":"QA-1","message":"test finding"}]'
        )
        self.wfile.write(
            json.dumps({"choices": [{"message": {"content": text}}]}).encode()
        )


server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Mock)
threading.Thread(target=server.serve_forever, daemon=True).start()


def config(mode, model="fixture"):
    send(
        "workspace/didChangeConfiguration",
        {
            "settings": {
                "sentinel": {
                    "ai": dict(
                        provider="openai_compat",
                        baseUrl="http://127.0.0.1:%d/v1" % server.server_port,
                        model=model,
                        deepScan=mode,
                    )
                }
            }
        },
    )


def savefile():
    send("textDocument/didSave", {"textDocument": {"uri": uri("mock.py")}})


def command(name, args):
    send(
        "workspace/executeCommand",
        {"command": "sentinel." + name, "arguments": args},
        5,
    )


def complete():
    states = [wait("sentinel/aiScanState")["status"] for i in range(2)]
    return states == ["scanning", "done"]


config("manual")
d = openfile("mock.py", "pickle.loads(data)")
savefile()
time.sleep(0.4)
check(ai, "Manual mode skips save", not requests)
command("aiDeepScan", [uri("mock.py")])
check(ai, "Manual scan runs", complete() and len(requests) == 1)
savefile()
merged = wait("textDocument/publishDiagnostics")["diagnostics"]
check(ai, "Static and AI findings merge", len(merged) == 2, merged)
config("onSave", "fixture2")
savefile()
check(ai, "Changing model invalidates cache", complete() and len(requests) == 2)
savefile()
time.sleep(0.5)
check(ai, "Unchanged save uses cache", len(requests) == 2)
config("off")
savefile()
time.sleep(0.3)
check(ai, "Off skips save", len(requests) == 2)
command("aiDeepScan", [uri("mock.py")])
time.sleep(0.7)
check(
    ai,
    "Off blocks manual requests",
    len(requests) == 2,
    f"{len(requests)-2} extra requests",
)
config("manual")
args = action("mock.py", d[0])[0]["command"]["arguments"]
command("aiFix", args)
edit = wait("workspace/applyEdit")["edit"]["changes"][uri("mock.py")][0]
check(
    ai,
    "Mock AI fix returned as workspace edit",
    edit["newText"] == "json.loads(data)",
    edit,
)
save("ai-lifecycle", ai)
send("shutdown", {}, 9)
wait(9)
send("exit")
p.wait(timeout=5)
check(rows, "Graceful shutdown", p.returncode == 0)
save("editor", rows)
