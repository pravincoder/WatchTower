from common import *

rows = []


def run(folder):
    return json.loads(sp.check_output([BIN, "review"], cwd=folder, timeout=30))


folder = Path("Online Store")
folder.mkdir(exist_ok=True)


def f(name, body):
    write(folder / name, body)


git(folder, "init", "-q")
f("pricing.py", "def price(x):\n    return x\n")
check(rows, "First commit pending", len(run(folder)["Impacts"] or []) == 1)
f("cart.py", "from pricing import price as total\nprint(total(2))\n")
f("tests/test_cart.py", "import pricing as p\nassert p.price(1)==1\n")
f("obsolete.py", "def shipping(): pass\n")
f("dispatch.py", "from obsolete import shipping\nshipping()\n")
f("other.py", "from vendor import price\nprice(3)\n")
f("customer.py", "def lookup(x):\n    return x\n")
f("comments.py", "pickle.loads(payload)\n")
f("brand.py", 'class Shop:\n    def label(self): return "A"\n')
f(".gitignore", "ignored.py\n.vscode/\n")
git(folder, "add", ".")
git(folder, "commit", "-qm", "QA fixture")
check(rows, "Clean checkout", not run(folder)["Changes"])
f("pricing.py", "def price(x, tax):\n    return x+tax\n")
git(folder, "add", "pricing.py")
git(folder, "rm", "-q", "obsolete.py")
f("customer.py", "def lookup(x):\n    return str(x)\n")
f("comments.py", "pickle.loads(payload)\n# unrelated comment\n")
f("brand.py", 'class Shop:\n    def label(self): return "B"\n')
f("ignored.py", "pickle.loads(data)")
f(
    "new inventory.py",
    "def inventory(items=[]):\n    try:\n        return items\n    except:\n        pass\n",
)
f(
    "dup.py",
    "def one(x):\n    a=x\n    b=a\n    c=b\n    return c\ndef two(x):\n    a=x\n    b=a\n    c=b\n    return c\n",
)
f("new.py", "pickle.loads(x)\n")
f("big.py", "#" + "z" * 1050000)
f("wide.py", "#" + "x" * 25000)
f("invalid.py", "def bad(:\n")
f("orders.py", "from pricing import price\nprice(*args)\nprice(2, tax=3)\n")
f("a/tool.py", "def locate(): pass\n")
f("b/tool.py", "def locate(): pass\n")
f("a/caller.py", "from .tool import locate\nlocate()\n")
f("fake.py", "class Other:\n    def render(self): pass\n")
f("link-target.txt", "dummy")
(folder / "linked.py").symlink_to("link-target.txt")
r = run(folder)
write("results/git-snapshot.txt", json.dumps(r, indent=2))
changes = {c["File"]: c for c in r["Changes"]}
imp = {i["Name"]: i for i in r["Impacts"]}
refs = imp["price"]["References"]


def t(title, ok, info=""):
    check(rows, title, ok, info)


t("Staged signature", imp["price"]["Status"] == "Signature changed")
t("Unstaged function body", imp["lookup"]["Status"] == "Body changed")
t(
    "Removed function still called",
    imp["shipping"]["Status"] == "Removed"
    and imp["shipping"]["References"][0]["File"] == "dispatch.py",
)
t("Nested method", imp["Shop.label"]["Status"] == "Body changed")
t("Aliased function", any(x["File"] == "cart.py" for x in refs))
t(
    "Aliased module in test",
    any(x["Test"] and x["File"] == "tests/test_cart.py" for x in refs),
)
t(
    "Two broken positional callers",
    sum("Check arguments" in x["Note"] for x in refs) == 2,
    refs,
)
t("No collision with vendor module", not any(x["File"] == "other.py" for x in refs))
t(
    "Avoid guessing unpacked or keyword arguments",
    all("Check arguments" not in x["Note"] for x in refs if x["File"] == "orders.py"),
)
t(
    "Same-named modules in two packages",
    not any(i["References"] for i in r["Impacts"] if i["File"] == "b/tool.py"),
)
t("Git ignored file", "ignored.py" not in changes)
t("Untracked path with spaces", changes["new inventory.py"]["Added"] == 5)
t("Skip unchanged diagnostic", not changes["comments.py"]["Issues"])
t(
    "Numbered patch for staged file",
    changes["pricing.py"]["Removed"] == 2 and "+2 " in changes["pricing.py"]["Patch"],
)
t("Skip large source", any("big.py" in x for x in r["Warnings"]))
t("Skip symlink", any("linked.py" in x for x in r["Warnings"]))
t("Patch limit", not changes["wide.py"]["Patch"])
t("Incomplete syntax warning", any("invalid.py" in x for x in r["Warnings"]))
for file, kind in [
    ("new inventory.py", "Shared default"),
    ("new inventory.py", "Error handling"),
    ("customer.py", "Test suggestion"),
    ("dup.py", "Duplicate body"),
    ("new.py", "SEC-002"),
]:
    t(kind, any(x["Kind"] == kind for x in changes[file]["Issues"] or []))
t("Test call prevents test suggestion", not changes["pricing.py"]["Issues"])
save("git", rows)
