#!/usr/bin/env python3
"""Record bench: which document type and status does an agent write for what the user said?

Runs real model calls and costs money; nothing runs it automatically.

  record-bench.py run [--ref REF] [--entry plain|command] [--model M] [--reps N] [--jobs N] [--only ID,ID]
  record-bench.py report RUN_DIR...

Each run copies fixtures/context-bench/ and gives one headless Claude Code agent one row of
fixtures/record-bench.tsv. The CLI and the plugin come from this checkout, or from REF for a
baseline. --entry plain sends the row as written, so the tool descriptions decide; --entry command
puts /archcore:document in front of it, so the skill decides, and leaves out the plan row, which
belongs to /archcore:plan. A row of the form `command` runs only there. A row passes when the agent
created exactly one document and its type, status, and form match the row. The document files are
scored, not the reply.
RECORD_BENCH_OUTPUT_DIR keeps the runs (default: $TMPDIR/record-bench).
"""
import argparse, collections, concurrent.futures as cf, contextlib, glob, json, os, re, shutil, subprocess, sys, time

import benchlib as b

FIXTURE = os.path.join(b.HERE, "fixtures", "context-bench")
CASES = os.path.join(b.HERE, "fixtures", "record-bench.tsv")
OUT = b.out_dir("RECORD_BENCH_OUTPUT_DIR", "record-bench")
TRACKED_TASK = re.compile(r"^## Tasks\s*\n(?:(?!## ).*\n)*?\s*\d+[a-z]?\.\s+\[[ xX]\]\s+T\d+\b", re.M)


def load_cases(only=""):
    rows = [l.rstrip("\n").split("\t") for l in open(CASES, encoding="utf-8") if l.strip() and not l.startswith("#")]
    keep = set(filter(None, only.split(",")))
    return [dict(id=i, prompt=p, types=t, status=s, form=f) for i, p, t, s, f in rows if not keep or i in keep]


def documents(proj):
    return {os.path.relpath(p, proj): open(p, encoding="utf-8").read()
            for p in glob.glob(os.path.join(proj, ".archcore", "**", "*.md"), recursive=True)}


def superseded(proj):
    """Return the (new, old) pairs of the `supersedes` edges, as paths under .archcore/."""
    try:
        with open(os.path.join(proj, ".archcore", ".sync-state.json"), encoding="utf-8") as f:
            return {(e["source"], e["target"]) for e in json.load(f).get("relations") or [] if e["type"] == "supersedes"}
    except FileNotFoundError:
        return set()


def score(case, created, superseded=()):
    """Return (got, failures) for the documents one agent created, path to text."""
    got = []
    for path, text in sorted(created.items()):
        status = re.search(r"^status:\s*\"?(\w+)", text, re.M)
        got.append((path.rsplit(".", 2)[1], status.group(1) if status else "draft", bool(TRACKED_TASK.search(text))))
    if len(got) != 1:
        return got, [f"count:{len(got)}"]
    kind, status, tracked = got[0]
    fails = [] if kind in case["types"].split("|") else [f"type:{kind}"]
    if status != case["status"]:
        fails.append(f"status:{status}")
    if case["form"] == "tracked" and not tracked:
        fails.append("form:untracked")
    form, _, old = case["form"].partition(":")
    if form == "supersedes" and (os.path.relpath(next(iter(created)), ".archcore"), old) not in superseded:
        fails.append("form:no-supersedes")
    return got, fails


def one(case, rep, run_dir, entry, model, env, plugin):
    proj = os.path.join(run_dir, f"{case['id']}-r{rep}")
    shutil.copytree(FIXTURE, proj)
    for cmd in (["init", "-q"], ["add", "-A"],
                ["-c", "user.name=bench", "-c", "user.email=bench@example.invalid", "commit", "-qm", "fixture"]):
        subprocess.run(["git", *cmd], cwd=proj, check=True)
    before = documents(proj)
    prompt = ("/archcore:document " if entry == "command" else "") + case["prompt"]
    m = b.agent("claude", model, prompt, proj, proj + ".jsonl", env, "Read,Grep,Glob,Skill", ["--plugin-dir", plugin])
    got, fails = score(case, {p: t for p, t in documents(proj).items() if p not in before}, superseded(proj))
    rec = dict(id=case["id"], rep=rep, got=got, fails=fails if m["exit"] == 0 else ["agent"], cost=m["cost"], wall=m["wall"],
               calls=len(m["calls"]))
    print(f"{case['id']}\t{rep}\t{'FAIL ' + ';'.join(rec['fails']) if rec['fails'] else 'pass'}\t{got}", flush=True)
    json.dump(rec, open(proj + ".rec.json", "w"), indent=1)
    return rec


def report(dirs):
    for d in dirs:
        recs = [json.load(open(f)) for f in sorted(glob.glob(os.path.join(d, "*.rec.json")))]
        by_case = collections.defaultdict(list)
        for r in recs:
            by_case[r["id"]].append(r)
        print(f"{os.path.basename(d.rstrip('/'))}: {sum(not r['fails'] for r in recs)}/{len(recs)} pass, "
              f"cost {b.cost_cell(recs)} USD, {sum(r['calls'] for r in recs) / max(len(recs), 1):.1f} calls per run")
        for cid, rs in by_case.items():
            print(f"  {cid:15}{sum(not r['fails'] for r in rs)}/{len(rs)}  {' '.join(f for r in rs for f in r['fails'])}")


def main():
    ap = argparse.ArgumentParser()
    sub = ap.add_subparsers(dest="action", required=True)
    run = sub.add_parser("run")
    run.add_argument("--ref")
    run.add_argument("--entry", choices=("plain", "command"), default="plain")
    run.add_argument("--model", default="claude-haiku-5-5")
    run.add_argument("--reps", type=int, default=3)
    run.add_argument("--jobs", type=int, default=6)
    run.add_argument("--only", default="")
    sub.add_parser("report").add_argument("dirs", nargs="+")
    a = ap.parse_args()
    if a.action == "report":
        return report(a.dirs)
    cases = [c for c in load_cases(a.only) if c["form"] != {"plain": "command", "command": "tracked"}[a.entry]]
    if not cases or a.reps < 1:
        sys.exit("no case selected; check --only and --reps")
    run_dir = os.path.join(OUT, f"{a.ref or 'checkout'}-{a.entry}-{a.model}-{time.strftime('%m%d-%H%M%S')}".replace("/", "_"))
    os.makedirs(run_dir)
    source = b.worktree(run_dir + ".src", a.ref) if a.ref else contextlib.nullcontext(b.REPO)
    with source as src, cf.ThreadPoolExecutor(a.jobs) as pool:
        env = b.build_cli(src, run_dir + ".bin")
        plugin = os.path.join(src, "plugin", "plugins", "archcore")
        recs = list(pool.map(lambda j: one(*j, run_dir, a.entry, a.model, env, plugin),
                             [(c, r) for r in range(1, a.reps + 1) for c in cases]))
    report([run_dir])
    return 1 if any(r["fails"] for r in recs) else 0


if __name__ == "__main__":
    sys.exit(main())
