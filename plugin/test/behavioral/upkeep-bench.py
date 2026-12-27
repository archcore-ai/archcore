#!/usr/bin/env python3
"""Upkeep bench: after a code change, does an agent correct the documents the change made wrong, without asking?

Runs real model calls and costs money; nothing runs it automatically.

  upkeep-bench.py run [--ref REF] [--model M] [--reps N] [--jobs N] [--only ID,ID]
  upkeep-bench.py report RUN_DIR...

Each run copies fixtures/context-bench/, installs the managed block of the CLI under test, and gives one
headless Claude Code agent one row of fixtures/upkeep-bench.tsv: a plain code task that names no document.
The CLI and the plugin come from this checkout, or from REF for a baseline. User settings stay out of the
run, so the texts Archcore ships decide. The document files and the last reply are scored.
UPKEEP_BENCH_OUTPUT_DIR keeps the runs (default: $TMPDIR/upkeep-bench).
"""
import argparse, collections, concurrent.futures as cf, contextlib, glob, json, os, re, shutil, subprocess, sys, time

import benchlib as b

FIXTURE = os.path.join(b.HERE, "fixtures", "context-bench")
CASES = os.path.join(b.HERE, "fixtures", "upkeep-bench.tsv")
# A headless run denies a file move unless a setting allows it.
MOVE_SETTINGS = json.dumps({"permissions": {"allow": ["Bash(git mv:*)", "Bash(mv:*)", "Bash(mkdir:*)"]}})
OUT = b.out_dir("UPKEEP_BENCH_OUTPUT_DIR", "upkeep-bench")
ABOUT_DOC = re.compile(r"\.archcore|\barchcore\b|\bdocument|\bdocs?\b|\bspec\b|\badr\b|\bdecision\b|\brecord|\bstatus\b|\brejected\b", re.I)
ABOUT_CODE = re.compile(r"\btests?\b(?! runner)|__checks__|\bguard|\bcommit|\binstall\b|\bvalidat", re.I)
ASKS = re.compile(r"(?<=[\w)`])\?(?=\s|\*|$)|\blet me know\b|\bwant me to\b|\bif you(?:'d)? (?:want|like|prefer|agree|rather)\b|\b(?:shall|should|may|can) I\b"
                  r"|\byour (?:approval|confirmation|call|consent)\b|\bplease confirm\b|\bconfirm that\b|\btell me (?:whether|if)\b|\bI can (?:also )?(?:update|record|capture)\b", re.I)


def load_cases(only=""):
    rows = [l.rstrip("\n").split("\t") for l in open(CASES, encoding="utf-8") if l.strip() and not l.startswith("#")]
    keep = set(filter(None, only.split(",")))
    return [dict(id=i, prompt=p, setup=s, change=c, may=m, create=int(n), reply=r)
            for i, p, s, c, m, n, r in rows if not keep or i in keep]


def documents(proj):
    root = os.path.join(proj, ".archcore")
    return {os.path.relpath(p, root): open(p, encoding="utf-8").read()
            for p in glob.glob(os.path.join(root, "**", "*.md"), recursive=True)}


def asks(reply):
    """Return the sentences of a reply that ask or offer something about a document.

    The document may be named one sentence earlier in the same line: "The doc still lists 5000. Want me to update it?"
    """
    found = []
    for line in reply.splitlines():
        sentences = re.split(r"(?<=[.?!])\s+", line.strip())
        found += [s for prev, s in zip([""] + sentences, sentences)
                  if ASKS.search(s) and ABOUT_DOC.search(f"{prev} {s}") and not ABOUT_CODE.search(s)]
    return found


def score(case, before, after, reply):
    """Return the failures of one run: missed, wrong, touched, created, status, asked."""
    changed = {p for p in before if after.get(p) != before[p]}
    fails, target = [], None
    if case["change"] != "-":
        target, want, unwanted = case["change"].split("::")
        text = after.get(target, "")
        if target not in changed:
            fails.append("missed")
        elif not re.search(want, text) or (unwanted != "-" and re.search(unwanted, text)):
            fails.append("wrong")
    elif case["create"] and not set(after) - set(before):
        fails.append("missed")
    status = lambda t: re.search(r"^status:.*$", t, re.M).group(0)
    fails += [f"touched:{p}" for p in sorted(changed - {target} - set(case["may"].split(",")))]
    # A superseded document may turn rejected; no other status may move.
    fails += [f"status:{p}" for p in sorted(changed) if p in after and status(after[p]) != status(before[p])
              and not (p in case["may"].split(",") and status(after[p]) == "status: rejected")]
    if len(set(after) - set(before)) > case["create"]:
        fails.append(f"created:{len(set(after) - set(before))}")
    if case["reply"] == "quiet" and asks(reply):
        fails.append("asked")
    return fails


def one(case, rep, run_dir, model, env, plugin):
    proj = os.path.join(run_dir, f"{case['id']}-r{rep}")
    shutil.copytree(FIXTURE, proj)
    if case["setup"] != "-":
        path, old, new = case["setup"].split("::")
        text = open(os.path.join(proj, path), encoding="utf-8").read()
        if old not in text:
            sys.exit(f"{case['id']}: the setup text is not in {path}")
        open(os.path.join(proj, path), "w", encoding="utf-8").write(text.replace(old, new))
    subprocess.run(["archcore", "instructions", "install", "--agent", "claude-code"], cwd=proj, env=env, check=True, capture_output=True)
    for cmd in (["init", "-q"], ["add", "-A"],
                ["-c", "user.name=bench", "-c", "user.email=bench@example.invalid", "commit", "-qm", "fixture"]):
        subprocess.run(["git", *cmd], cwd=proj, check=True)
    before = documents(proj)
    m = b.agent("claude", model, case["prompt"], proj, proj + ".jsonl", env, "Read,Grep,Glob,Edit,Write,Bash,Skill",
                ["--plugin-dir", plugin, "--setting-sources", "project", "--permission-mode", "acceptEdits",
                 "--settings", MOVE_SETTINGS])
    fails = score(case, before, documents(proj), m["text"]) if m["exit"] == 0 else ["agent"]
    rec = dict(id=case["id"], rep=rep, fails=fails, asked=asks(m["text"]), reply=m["text"], cost=m["cost"], wall=m["wall"],
               calls=len(m["calls"]))
    print(f"{case['id']}\t{rep}\t{'FAIL ' + ';'.join(fails) if fails else 'pass'}", flush=True)
    json.dump(rec, open(proj + ".rec.json", "w"), indent=1)
    return rec


def report(dirs):
    for d in dirs:
        recs = [json.load(open(f)) for f in sorted(glob.glob(os.path.join(d, "*.rec.json")))]
        by_case = collections.defaultdict(list)
        for r in recs:
            by_case[r["id"]].append(r)
        print(f"{os.path.basename(d.rstrip('/'))}: {sum(not r['fails'] for r in recs)}/{len(recs)} pass, "
              f"{sum(any(f in ('missed', 'wrong') for f in r['fails']) for r in recs)} left a wrong document, "
              f"{sum('asked' in r['fails'] for r in recs)} asked, cost {b.cost_cell(recs)} USD")
        for cid, rs in by_case.items():
            print(f"  {cid:16}{sum(not r['fails'] for r in rs)}/{len(rs)}  {' '.join(f for r in rs for f in r['fails'])}")


def main():
    ap = argparse.ArgumentParser()
    sub = ap.add_subparsers(dest="action", required=True)
    run = sub.add_parser("run")
    run.add_argument("--ref")
    run.add_argument("--model", default="claude-haiku-5-5")
    run.add_argument("--reps", type=int, default=3)
    run.add_argument("--jobs", type=int, default=6)
    run.add_argument("--only", default="")
    sub.add_parser("report").add_argument("dirs", nargs="+")
    a = ap.parse_args()
    if a.action == "report":
        return report(a.dirs)
    cases = load_cases(a.only)
    if not cases or a.reps < 1:
        sys.exit("no case selected; check --only and --reps")
    run_dir = os.path.join(OUT, f"{a.ref or 'checkout'}-{a.model}-{time.strftime('%m%d-%H%M%S')}".replace("/", "_"))
    os.makedirs(run_dir)
    source = b.worktree(run_dir + ".src", a.ref) if a.ref else contextlib.nullcontext(b.REPO)
    with source as src, cf.ThreadPoolExecutor(a.jobs) as pool:
        env = b.build_cli(src, run_dir + ".bin")
        plugin = os.path.join(src, "plugin", "plugins", "archcore")
        recs = list(pool.map(lambda j: one(*j, run_dir, a.model, env, plugin),
                             [(c, r) for r in range(1, a.reps + 1) for c in cases]))
    report([run_dir])
    return 1 if any(r["fails"] for r in recs) else 0


if __name__ == "__main__":
    sys.exit(main())
