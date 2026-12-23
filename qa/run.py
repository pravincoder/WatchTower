"""Run packaged Watchtower checks in a new disposable workspace. See docs/release-testing.md."""

import argparse
import collections
import hashlib
import json
import os
from pathlib import Path
import platform
import shutil
import subprocess
import sys
import tempfile
import time
import xml.etree.ElementTree as ET
import zipfile

QA = Path(__file__).resolve().parent
ROOT = QA.parent
GROUPS = {
    "static": ("static", "bulk"),
    "editor": ("editor", "quickfix", "ai-lifecycle"),
    "inflight": ("inflight",),
    "providers": ("providers",),
    "setup": ("setup",),
    "git": ("git",),
    "browser": ("browser",),
    "vscode": ("vscode",),
    "ollama": ("live-local",),
}
DEFAULT = [key for key in GROUPS if key != "ollama"]
CATALOG = json.loads((QA / "catalog.json").read_text(encoding="utf-8"))


def host():
    arch = {"amd64": "x64", "x86_64": "x64", "aarch64": "arm64", "arm64": "arm64"}[
        platform.machine().lower()
    ]
    return sys.platform + "-" + arch


def verify(group, rows):
    expected = collections.Counter(CATALOG[group])
    actual = collections.Counter()
    for label, status, detail in rows:
        if status not in ("PASS", "FAIL"):
            raise ValueError(f"Unknown status {status}")
        actual[label] += 1
    if actual != expected:
        raise ValueError(
            f"{group}: missing {list((expected-actual).elements())}, unexpected {list((actual-expected).elements())}"
        )


def commands(suite, work, archive):
    py = sys.executable
    if suite == "vscode":
        code = shutil.which("code")
        if not code:
            raise RuntimeError("Install the VS Code command line launcher (code).")
        base = [
            code,
            "--disable-telemetry",
            "--user-data-dir",
            work / "profile",
            "--extensions-dir",
            work / "extensions",
        ]
        return [
            [py, "prepare.py"],
            base + ["--install-extension", archive],
            base
            + [
                "--extensionDevelopmentPath=" + str(work / "harness"),
                "--extensionTestsPath=" + str(work / "vscode.js"),
                "--skip-welcome",
                "--disable-workspace-trust",
                "--wait",
                work / "vscode-project",
            ],
        ]
    if suite in ("setup", "browser"):
        return [["node", suite + ".cjs"]]
    return [
        [
            py,
            {"static": "cases", "git": "git_cases", "ollama": "local"}.get(suite, suite)
            + ".py",
        ]
    ]


def collect(suite, work, archive, env, out):
    start = time.monotonic()
    log = out / (suite + ".log")
    with log.open("w", encoding="utf-8") as f:
        for command in commands(suite, work, archive):
            subprocess.run(
                command,
                cwd=work,
                env=env,
                stdout=f,
                stderr=subprocess.STDOUT,
                check=True,
                timeout=360 if suite == "ollama" else 150,
            )
    collected = []
    for group in GROUPS[suite]:
        rows = json.loads(
            (work / "results" / (group + ".json")).read_text(encoding="utf-8")
        )
        verify(group, rows)
        collected.extend(
            {
                "suite": suite,
                "area": group,
                "name": label,
                "status": status,
                "detail": str(detail),
            }
            for label, status, detail in rows
        )
    print(
        f"  {len(collected)} checks, {sum(r['status']=='FAIL' for r in collected)} failed ({time.monotonic()-start:.1f}s)"
    )
    return collected


def write_reports(out, meta, rows, errors, previous):
    passed = sum(r["status"] == "PASS" for r in rows)
    failed = len(rows) - passed
    status = "INCOMPLETE" if errors else "BLOCKED" if failed else "PASSED"
    meta.update(status=status, passed=passed, failed=failed, checks=rows, errors=errors)
    (out / "report.json").write_text(
        json.dumps(meta, indent=2, ensure_ascii=False) + "\n", encoding="utf-8"
    )
    xml = ET.Element(
        "testsuite",
        name="Watchtower",
        tests=str(len(rows) + len(errors)),
        failures=str(failed),
        errors=str(len(errors)),
    )
    lines = [
        f"# Watchtower {meta['version']} · {status}",
        "",
        f"{passed} passed · {failed} failed · {len(errors)} incomplete suites · {meta['host']}",
        "",
        "Package SHA-256 `" + meta["sha256"] + "`",
        "",
        "Requested suites: " + ", ".join(meta["requested"]),
        "",
        "| Area | Pass | Fail |",
        "|---|---:|---:|",
    ]
    for area in dict.fromkeys(r["area"] for r in rows):
        counts = collections.Counter(r["status"] for r in rows if r["area"] == area)
        lines.append(f"| {area} | {counts['PASS']} | {counts['FAIL']} |")
    lines += ["", "## Investigate", ""]
    for suite, detail in errors.items():
        case = ET.SubElement(xml, "testcase", classname="infrastructure", name=suite)
        ET.SubElement(case, "error").text = detail
        lines.append(f"- INCOMPLETE · {suite} · {detail}")
    for item in rows:
        case = ET.SubElement(xml, "testcase", classname=item["area"], name=item["name"])
        if item["status"] == "FAIL":
            detail = item["detail"] or "Expected condition was false"
            ET.SubElement(case, "failure").text = detail
            lines.extend(
                [
                    f"- **{item['area']}** · {item['name']} · rerun with `--only {item['suite']}"
                    + (
                        f" --ollama {meta['model']}"
                        if item["suite"] == "ollama"
                        else ""
                    )
                    + "`",
                    "",
                    "      " + detail.replace("\n", "\n      "),
                    "",
                ]
            )
    if not errors and not failed:
        lines.append("No failures among the selected checks.")
    if previous:
        before = {(r["area"], r["name"]): r["status"] for r in previous["checks"]}
        after = {(r["area"], r["name"]): r["status"] for r in rows}
        lines.extend(["", "## Changes from " + previous["version"], ""])
        if before == after:
            lines.append("No case outcomes changed from the comparison report.")
        for key in sorted(before.keys() | after.keys()):
            old, new = before.get(key, "NOT RUN"), after.get(key, "NOT RUN")
            if old != new:
                lines.append(f"- {old} → {new} · {key[0]} · {key[1]}")
    (out / "report.md").write_text("\n".join(lines) + "\n", encoding="utf-8")
    ET.ElementTree(xml).write(out / "junit.xml", encoding="utf-8", xml_declaration=True)
    print(
        f"{status}: {passed} passed, {failed} failed, {len(errors)} incomplete.\n{out}/report.md"
    )
    return 2 if errors else int(bool(failed))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--vsix",
        type=Path,
        help="Universal package, defaults to the version in extension/package.json",
    )
    parser.add_argument(
        "--only", nargs="+", choices=list(GROUPS), help="Select one or more suites"
    )
    parser.add_argument(
        "--ollama", metavar="MODEL", help="Also test a local model on port 11434"
    )
    parser.add_argument("--compare", type=Path, help="Prior report.json")
    parser.add_argument(
        "--keep",
        action="store_true",
        help="Keep the disposable workspace for debugging",
    )
    args = parser.parse_args()
    if args.only and "ollama" in args.only and not args.ollama:
        parser.error("Use --ollama MODEL for live testing")
    if sys.flags.optimize:
        parser.error("Run without -O so package assertions remain enabled")
    selected = list(dict.fromkeys(args.only or DEFAULT))
    if args.ollama and "ollama" not in selected:
        selected.append("ollama")
    if "browser" in selected and "git" not in selected:
        selected.insert(0, "git")
    version = json.loads((ROOT / "extension/package.json").read_text())["version"]
    archive = (
        args.vsix or ROOT / f"extension/code-watch-tower-{version}.vsix"
    ).resolve()
    parent = ROOT / ".qa-results"
    parent.mkdir(exist_ok=True)
    out = Path(tempfile.mkdtemp(prefix=time.strftime("%Y%m%d-%H%M%S-"), dir=parent))
    work = Path(tempfile.mkdtemp(prefix="watchtower-qa-")).resolve()
    rows, errors = [], {}
    previous = None
    meta = dict(
        version="unknown",
        host=sys.platform,
        requested=selected,
        sha256="unavailable",
        model=args.ollama,
    )
    try:
        if args.compare:
            candidate = json.loads(args.compare.read_text(encoding="utf-8"))
            if not isinstance(candidate.get("checks"), list) or not isinstance(
                candidate.get("version"), str
            ):
                raise ValueError("Expected a previous report.json")
            for row in candidate["checks"]:
                if not all(
                    isinstance(row.get(k), str) for k in ("name", "area", "status")
                ):
                    raise ValueError("Invalid prior check")
            previous = candidate
        target = host()
        meta.update(
            host=target, sha256=hashlib.sha256(archive.read_bytes()).hexdigest()
        )
        with zipfile.ZipFile(archive) as package:
            manifest = json.loads(package.read("extension/package.json"))
            if (manifest["publisher"], manifest["name"]) != (
                "pravincoder",
                "code-watch-tower",
            ):
                raise ValueError("Unexpected extension identity")
            meta["version"] = manifest["version"]
            if not args.vsix and manifest["version"] != version:
                raise ValueError("Version mismatch")
            with (out / "package.log").open("w") as log:
                subprocess.run(
                    [
                        sys.executable,
                        ROOT / "scripts/check-package.py",
                        archive,
                        target,
                    ],
                    check=True,
                    stdout=log,
                    stderr=subprocess.STDOUT,
                    timeout=60,
                )
            package.extractall(work / "package")
        binary = (
            work
            / "package/extension/bin"
            / target
            / ("sentinel.exe" if sys.platform == "win32" else "sentinel")
        )
        binary.chmod(0o755)
        for pattern in ["*.py", "*.js", "*.cjs"]:
            for script in QA.glob(pattern):
                shutil.copy(script, work)
        shutil.copytree(QA / "harness", work / "harness")
        (work / ".disposable-test-root").touch()
        (work / "results").mkdir()
        env = {
            k: v
            for k, v in os.environ.items()
            if not k.startswith(
                (
                    "SENTINEL_AI_",
                    "GIT_DIR",
                    "GIT_WORK_TREE",
                    "GIT_INDEX_FILE",
                    "GIT_CONFIG_",
                    "GIT_OBJECT_",
                    "GIT_COMMON_DIR",
                    "VSCODE_IPC_HOOK_CLI",
                )
            )
        }
        env.update(
            WATCHTOWER_QA_ENGINE=str(binary),
            PYTHONUTF8="1",
            GIT_CONFIG_GLOBAL=os.devnull,
            WATCHTOWER_QA_MODEL=args.ollama or "",
            NODE_PATH=str(QA / "node_modules"),
            GIT_CONFIG_NOSYSTEM="1",
            GIT_TERMINAL_PROMPT="0",
            NO_PROXY="localhost,127.0.0.1",
        )
        for suite in selected:
            print("Running", suite, flush=True)
            try:
                rows.extend(collect(suite, work, archive, env, out))
            except Exception as exc:
                errors[suite] = f"{exc} (see {suite}.log)"
                print(errors[suite])
    except Exception as exc:
        errors["preflight"] = str(exc)
    finally:
        if (work / "fixed").is_dir():
            shutil.copytree(work / "fixed", out / "fixed")
        if (work / "results").exists():
            shutil.copytree(work / "results", out / "evidence")
        if args.keep:
            print("Fixtures retained at", work)
        else:
            shutil.rmtree(work, ignore_errors=True)
    return write_reports(out, meta, rows, errors, previous)


if __name__ == "__main__":
    sys.exit(main())
