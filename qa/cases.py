from common import *
from collections import defaultdict

cases = {}




def case(name, src, expected=""):
    cases[name] = expected.split()
    write("static/" + name, src + "\n")


case('web/debug.js', 'debugger;', 'JS-001')
case('web/check.ts', 'function valid(n: number) { return n === NaN; }', 'JS-003')
case('web/view.tsx', 'const label = (n: number) => <b>{n !== Number.NaN}</b>;', 'JS-003')
case('web/view.jsx', 'if (ready = true) render(<App />);', 'JS-002')
case('web/key.mjs', 'const key = "sk-DUMMY";', 'SEC-001')
case('web/clean.cjs', '// debugger;\nif (x === 3) console.log("x == NaN");', '')
case('web/ok.cts', 'const ok: boolean = Number.isNaN(x);', '')
case('web/ignored.mts', '// sentinel-ignore: JS-001\ndebugger;', '')
case('web/intent.js', 'if ((match = next())) use(match);', '')
case('web/ignore-string.ts', 'const s = "// sentinel-ignore";\ndebugger;', 'JS-001')
case('web/no-python.js', 'pickle.loads(data);', '')
case('web/vendor.min.js', 'debugger;', '')
case('editor/literal.py', 'if x is "ok": pass', 'PY-001')
case('editor/number.py', 'if x is not 0: pass', 'PY-001')
case('editor/none.py', 'if x is None or x is False: pass', '')

case(
    "billing/sql.py",
    'cursor.execute(f"SELECT name FROM customers WHERE id={customer}")',
    "SEC-003",
)
case(
    "billing/bound.py",
    'cursor.execute("SELECT name FROM customers WHERE id=?", (customer,))',
)
case(
    "billing/concatenation.py",
    'db.execute("SELECT name FROM users WHERE id="+user_id)',
    "SEC-003",
)
case(
    "billing/batch.py",
    'cursor.executemany(f"INSERT INTO {table} VALUES (?)", rows)',
    "SEC-003",
)
case("billing/literal.py", 'cursor.execute("SELECT 1")')
case("billing/fixed_f_string.py", 'cursor.execute(f"SELECT 1")')
case(
    "billing/indirect.py",
    'query=f"SELECT name FROM customers WHERE id={customer}"\ncursor.execute(query)',
    "SEC-003",
)
case("accounts/demo.py", 'TOKEN="sk-DUMMY-DO-NOT-USE"', "SEC-001")
case("accounts/github.py", 'token="ghp_TEST_ONLY_PLACEHOLDER"', "SEC-001")
case("accounts/aws.py", 'key="AKIA_FAKE_SAMPLE"', "SEC-001")
case("accounts/env.py", 'import os\nTOKEN=os.getenv("API_KEY")')
git("static/accounts", "init", "-q")
write("static/accounts/.gitignore", "!.env\n!.env.local\n")
case("accounts/.env", "DB_PASSWORD=dummy", "SEC-001")
case("accounts/.env.local", "TOKEN=dummy", "SEC-001")
case("accounts/placeholder.py", 'LOCALE="sk-SK"')
case("accounts/docs.py", "# sk-DUMMY-TOKEN\npass")
case('accounts/s3_path.py', 'path = f"{KNOWLEDGE_S3_PREFIX}/{folder_path}/"', '')
case('accounts/jinja_path.py', 'path = "{{KNOWLEDGE_S3_PREFIX}}/{{folder_path}}/"', '')
case('accounts/nested_path.py', 'path = rf"{config.storage.bucket}/{folder_path.lower()}/"', '')
case('accounts/dynamic_key.py', 'key = f"sk-{runtime_key}"', '')
case('accounts/literal_key.py', 'key = f"sk-DUMMY-{suffix}"', 'SEC-001')
case('accounts/literal_part.py', 'url = f"{base}/abcdefghijklmnopqrstuvwxyz0123456789"', 'SEC-001')
case('accounts/nested_key.py', 'value = f"{lookup(\'sk-DUMMY\')}"', 'SEC-001')
case("accounts/entropy.py", 'SECRET="abcdefghijklmnopqrstuvwxyz0123456789"', "SEC-001")
case("data/pickle.py", "import pickle\nobj=pickle.loads(payload)", "SEC-002")
case("data/load.py", "import pickle\npickle.load(source)", "SEC-002")
case("data/alias.py", "import pickle as p\np.loads(payload)", "SEC-002")
case("data/job.py", "import joblib\njoblib.load(path)", "SEC-002")
case("data/json.py", "import json\njson.loads(data)")
case("data/torch.py", "import torch\ntorch.load(path)", "SEC-002")
case("data/torch_safe.py", "import torch\ntorch.load(path, weights_only=True)")
case(
    "data/torch_false.py",
    "import torch\ntorch.load(path, weights_only=False)",
    "SEC-002",
)
case("chat/system.py", 'system_prompt=f"Answer as {role}"', "AI-001")
case("chat/message.py", 'msg={"role":"system","content":f"Use {context}"}', "AI-001")
case("chat/user.py", 'msg={"role":"user","content":f"Hi {name}"}')
case("chat/static.py", 'system_prompt="Always be concise"')
case("chat/empty.py", 'system_prompt=f"Always be concise"')
case(
    "training/bad.py",
    "scaled=scaler.fit_transform(X)\ntrain_test_split(scaled,y)",
    "ML-001",
)
case("training/good.py", "train,test=train_test_split(X)\nscaler.fit(train)")
case(
    "training/scope.py",
    "def a(x):\n    scaler.fit(x)\ndef b(z):\n    return train_test_split(z)",
)
case(
    "inference/bad.py",
    "import torch\ndef predict(model,x):\n    return model(x)",
    "ML-002",
)
case(
    "inference/good.py",
    "import torch\ndef predict(model,x):\n    with torch.no_grad():\n        return model(x)",
)
case(
    "inference/decorator.py",
    "import torch\n@torch.inference_mode()\ndef predict(model,x):\n    return model(x)",
)
case("inference/plain.py", "def predict_total(x):\n    return sum(x)")
case("editor/ignore.py", "# sentinel-ignore: SEC-002\npickle.loads(x)")
case("editor/all.py", "# sentinel-ignore\npickle.loads(x)")
case("editor/other_rule.py", "# sentinel-ignore: ML-001\npickle.loads(x)", "SEC-002")
case("editor/inline.py", "pickle.loads(x) # sentinel-ignore: SEC-002")
case("editor/broken.py", "def unfinished(\n")
case("editor/empty.py", "")
case("editor/नमस्ते space.py", "pickle.loads(x)", "SEC-002")
case("editor/windows.py", "import pickle\r\npickle.loads(data)\r", "SEC-002")
case("editor/notes.txt", "pickle.loads(data)")
case(
    "editor/combined.py",
    'import pickle\npickle.loads(x)\ncursor.execute(f"SELECT {x}")\nsystem_prompt=f"Hi {x}"',
    "SEC-002 SEC-003 AI-001",
)
write("static/accounts/ignored/.gitignore", ".env*\n!.env.local\n")
case('outside/.env', 'DB_PASSWORD=dummy', '')
case('accounts/ignored/.env', 'TOKEN=dummy', '')
case('accounts/ignored/.env.local', 'TOKEN=dummy', 'SEC-001')
case('accounts/.env.staged', 'TOKEN=dummy', 'SEC-001')
case('accounts/.env.example', 'TOKEN=\nPASSWORD=changeme\nAPI_KEY=your_key_here', '')
case('accounts/.env.sample', 'export API_KEY="sk-proj-test-only-123456"', 'SEC-001')
case('accounts/.env.template', 'DB_PASSWORD=${DB_PASSWORD}\nPORT=3000', '')
case('accounts/.environment', 'KEY=dummy', '')
case('accounts/.env.development', 'TOKEN=dummy', '')
case('accounts/space dir/.env', 'TOKEN=dummy', 'SEC-001')
git("static/accounts", "add", "-f", ".env.staged")
write("static/accounts/.gitignore", "!.env\n!.env.local\n.env.staged\n.env.development\n")
write("expectations.json", json.dumps(cases, indent=2, ensure_ascii=False))


def scan(folder, binary=BIN, *args):
    result = sp.run([binary, "scan", "--path", folder, *args], timeout=45, capture_output=True)
    assert result.returncode in [0, 1], result.stderr
    return json.loads(result.stdout) or []


found = defaultdict(list)
for x in scan("static", BIN, "--environment", "production"):
    found[Path(x["file_path"]).relative_to("static").as_posix()].append(x["rule_id"])
rows = []
for name, want in cases.items():
    got = found[name]
    check(rows, name, sorted(got) == sorted(want), f"expected {want}, got {got}")
write("modes/client.ts", "fetch('http://localhost:3000/api'); debugger;")
write("modes/service.py", "DEBUG = True\nrequests.get(url)\n")
for mode, expected in [("development", ["REL-002"]), ("production", ["DEP-001", "DEP-002", "JS-001", "REL-002"])]:
    args = [] if mode == "development" else ["--environment", mode]
    actual = sorted(d["rule_id"] for d in scan("modes", BIN, *args))
    check(rows, mode + " CLI rules", actual == expected, actual)
save("static", rows)
rows = []
for n in range(240):
    write(
        f"bulk/batch{n%12}/module{n}.py",
        "pickle.loads(x)" if n % 10 == 0 else "total = sum(items)",
    )
write("bulk/large.py", "value = 1\n" * 10000 + "pickle.loads(x)\n")
t = time.monotonic()
out = scan("bulk")
check(
    rows,
    "Native • 241 files including 10,001 lines",
    len(out) == 25 and len(set(x["file_path"] for x in out)) == 25,
    f"{len(out)} findings in {time.monotonic()-t:.2f}s",
)
for row in out:
    file = Path(row["file_path"]).resolve()
    if not file.is_relative_to(ROOT / "bulk"):
        raise ValueError("Unexpected file in scan")
    write(file, "total = sum(items)")
remaining = scan("bulk")
check(rows, "Clean rescan after fixing all 25 findings", not remaining, len(remaining))
save("bulk", rows)
