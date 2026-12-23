from pathlib import Path
import subprocess as sp, json, os, sys, time, platform

ROOT = Path(__file__).resolve().parent
if not (ROOT / ".disposable-test-root").exists():
    raise RuntimeError("Use python3 qa/run.py to run inside a fresh sandbox")
os.chdir(ROOT)
BIN = Path(os.environ["WATCHTOWER_QA_ENGINE"])


def save(group, rows):
    (ROOT / "results").mkdir(exist_ok=True)
    (ROOT / "results" / f"{group}.json").write_text(
        json.dumps(rows, indent=2, ensure_ascii=False)
    )
    print(group, len(rows), "cases", sum(x[1] == "PASS" for x in rows), "passed")
    for x in rows:
        if x[1] != "PASS":
            print(*x)


def check(rows, label, ok, detail=""):
    rows.append([label, "PASS" if ok else "FAIL", str(detail)])


def write(p, value):
    p = Path(p)
    p.parent.mkdir(exist_ok=True, parents=True)
    p.write_bytes(value.encode("utf-8"))


def git(d, *args):
    return sp.check_output(
        [
            "git",
            "-c",
            "user.name=QA",
            "-c",
            "user.email=qa@example.invalid",
            "-c",
            "commit.gpgsign=false",
            "-c",
            "core.hooksPath=/dev/null",
            *args,
        ],
        cwd=d,
    )
