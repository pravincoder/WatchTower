from common import *
import http.server, threading, queue

received = threading.Event()
finish = threading.Event()


class Mock(http.server.BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_POST(self):
        msg = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        received.set()
        finish.wait(8)
        self.send_response(200)
        self.end_headers()
        result = (
            "json.loads(data)"
            if "fixed" in msg["messages"][0]["content"]
            else '[{"line":1,"severity":"WARN","rule_id":"OLD","message":"Stale finding"}]'
        )
        self.wfile.write(
            json.dumps({"choices": [{"message": {"content": result}}]}).encode()
        )


srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Mock)
threading.Thread(target=srv.serve_forever, daemon=True).start()
rows = []
for mode in ["aiFix", "aiDeepScan"]:
    received.clear()
    finish.clear()
    p = sp.Popen([BIN, "serve"], stdin=sp.PIPE, stdout=sp.PIPE, stderr=sp.DEVNULL)
    messages = []

    def read(stream):
        while header := stream.readline():
            size = int(header.split(b":")[1])
            while stream.readline().strip():
                pass
            messages.append(json.loads(stream.read(size)))

    threading.Thread(target=read, args=(p.stdout,), daemon=True).start()

    def send(method, params={}, id=None):
        m = dict(method=method, params=params, jsonrpc="2.0")
        if id:
            m.update(id=id)
        b = json.dumps(m).encode()
        p.stdin.write(b"Content-Length: %d\r\n\r\n" % len(b) + b)
        p.stdin.flush()

    def wait(fn):
        for _ in range(150):
            if fn():
                return
            time.sleep(0.025)
        raise RuntimeError(messages)

    send("initialize", {}, 1)
    send("initialized")
    send(
        "workspace/didChangeConfiguration",
        {
            "settings": {
                "ai": dict(
                    provider="openai_compat",
                    baseUrl=f"http://127.0.0.1:{srv.server_port}/v1",
                    model="mock",
                    deepScan="manual",
                )
            }
        },
    )
    uri = (ROOT / "editor/mock.py").as_uri()
    send(
        "textDocument/didOpen",
        dict(
            textDocument=dict(
                uri=uri, languageId="python", version=1, text="pickle.loads(data)"
            )
        ),
    )
    wait(lambda: len(messages) >= 2)
    d = messages[-1]["params"]["diagnostics"][0]
    args = (
        [uri, d["range"], d["code"], d["message"], "pickle.loads(data)"]
        if mode == "aiFix"
        else [uri]
    )
    send(
        "workspace/executeCommand",
        {"command": "sentinel." + mode, "arguments": args},
        4,
    )
    assert received.wait(4)
    send(
        "textDocument/didChange",
        dict(
            textDocument=dict(uri=uri, version=2),
            contentChanges=[dict(text="print(42)")],
        ),
    )
    wait(lambda: any(m.get("params", {}).get("diagnostics") == [] for m in messages))
    messages.clear()
    finish.set()
    time.sleep(1.2)
    stale = any(
        m.get("method") == "workspace/applyEdit" or "Stale finding" in str(m)
        for m in messages
    )
    write("results/" + mode + "-trace.txt", json.dumps(messages, indent=2))
    check(
        rows,
        mode + " discards response after code changes",
        not stale,
        "Late edit or finding emitted for superseded text" if stale else "",
    )
    send("shutdown", {}, 9)
    send("exit")
    p.wait(timeout=4)
save("inflight", rows)
srv.shutdown()
