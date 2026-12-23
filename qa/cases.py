from common import *
from collections import defaultdict

cases = {}


def case(name, src, expected=""):
    cases[name] = expected.split()
    write("static/" + name, src + "\n")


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
case("accounts/.env", "DB_PASSWORD=dummy", "SEC-001")
case("accounts/.env.local", "TOKEN=dummy", "SEC-001")
case("accounts/placeholder.py", 'LOCALE="sk-SK"')
case("accounts/docs.py", "# sk-DUMMY-TOKEN\npass")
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
write("expectations.json", json.dumps(cases, indent=2, ensure_ascii=False))


def scan(folder, binary=BIN):
    result = sp.run([binary, "scan", "--path", folder], timeout=45, capture_output=True)
    assert result.returncode in [0, 1], result.stderr
    return json.loads(result.stdout) or []


found = defaultdict(list)
for x in scan("static"):
    found[Path(x["file_path"]).relative_to("static").as_posix()].append(x["rule_id"])
rows = []
for name, want in cases.items():
    got = found[name]
    check(rows, name, sorted(got) == sorted(want), f"expected {want}, got {got}")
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
