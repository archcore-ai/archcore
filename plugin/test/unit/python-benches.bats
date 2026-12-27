#!/usr/bin/env bats
# Harness integrity for the Python benches uses fake model processes; live runs are separate targets.

setup() {
  load '../helpers/common'
  common_setup
  command -v python3 >/dev/null 2>&1 || skip "python3 not found"
  export PYTHONPATH="$REPO_ROOT/test/behavioral"
  export BENCH_ARGS="$BATS_TEST_TMPDIR/args"
  export WRITER_BENCH_OUTPUT_DIR="$BATS_TEST_TMPDIR/out"
  cat > "$MOCK_BIN/claude" <<'MOCK'
#!/bin/sh
printf '%s\n' "$@" > "$BENCH_ARGS"
cat >/dev/null
case " $* " in
  *" stream-json "*)
    printf '%s\n' '{"type":"assistant","message":{"content":[{"type":"tool_use","name":"mcp__plugin_archcore_archcore__update_document","input":{"path":"p","edits":[{"old_string":"a","new_string":"b"}]}}]}}'
    printf '%s\n' '{"type":"result","result":"DONE","total_cost_usd":0.5,"usage":{"input_tokens":1,"cache_read_input_tokens":2,"cache_creation_input_tokens":3,"output_tokens":4}}' ;;
  *) printf '%s\n' '{"result":"```json\n[{\"label\":\"D1\",\"overall\":7}]\n```","num_turns":1}' ;;
esac
MOCK
  chmod +x "$MOCK_BIN/claude"
}

py() {
  run python3 -c "import importlib.util as u
def load(name):
    s = u.spec_from_file_location(name.replace('-', '_'), '$REPO_ROOT/test/behavioral/' + name + '.py')
    m = u.module_from_spec(s); s.loader.exec_module(m); return m
$1"
}

@test "count_findings adds the findings a capped report leaves out" {
  py "import benchlib as b
text = '[Archcore Precision] .archcore/x.adr.md (advisory):\n  - vague wording\n  - missing section: ## Context\n  - +3 more finding(s) not shown (report cap 5)\n\n[Archcore Cascade] x changed.\n  - y (implements this document)'
print(b.count_findings(text)[0], b.count_findings('[Archcore Cascade] only')[0])"
  assert_success
  assert_output '5 0'
}

@test "a Claude agent gets no built-in tools beyond the ones named, and its calls are parsed" {
  py "import benchlib as b, os
m = b.agent('claude', 'model', 'prompt', os.environ['BATS_TEST_TMPDIR'], os.environ['BATS_TEST_TMPDIR'] + '/a.jsonl', dict(os.environ), '')
print(m['calls'][0][1], m['calls'][0][3], m['out_tok'], m['in_tok'], m['cost'])"
  assert_success
  assert_output "update_document ['edits', 'path'] 4 6 0.5"
  run grep -A1 -Fx -- '--tools' "$BENCH_ARGS"
  assert_output "$(printf -- '--tools\n')"
  grep -Fxq -- 'mcp__plugin_archcore_archcore__create_document' "$BENCH_ARGS" || { fail "MCP tools are not pre-approved"; return 1; }
}

@test "the fan-out bench reads briefs with or without a json fence" {
  py "b = load('writer-fanout-bench')
fenced = 'Here:\n\`\`\`json\n[{\"filename\": \"x\", \"type\": \"adr\", \"brief\": \"B\"}]\n\`\`\`'
print(b.parse_briefs(fenced), b.parse_briefs('[{\"filename\": \"y\", \"type\": \"spec\", \"brief\": \"C\"}]'))"
  assert_success
  assert_output "{'x.adr': 'B'} {'y.spec': 'C'}"
}

@test "the update bench flags a changed kept section and a changed frontmatter" {
  py "b = load('edits-bench')
task = {'contains': ['new'], 'absent': ['old'], 'keep': ['## Keep']}
before = '---\ntitle: T\n---\n\n## Keep\nstay\n\n## Edit\nold\n'
good = before.replace('old', 'new')
print(b.ok(b.check(task, before, good)), b.ok(b.check(task, before, good.replace('stay', 'moved'))), b.ok(b.check(task, before, good.replace('title: T', 'title: U'))))"
  assert_success
  assert_output 'True False False'
}

@test "the judge runs Claude without tools or MCP servers and reports its tool use" {
  mkdir -p "$WRITER_BENCH_OUTPUT_DIR"
  py "j = load('writer-fanout-judge')
print(j.ask('opus', 'text', '$BATS_TEST_TMPDIR'))"
  assert_success
  assert_output "([{'label': 'D1', 'overall': 7}], 0)"
  grep -Fxq -- '--strict-mcp-config' "$BENCH_ARGS" || { fail "judge keeps MCP servers"; return 1; }
  run grep -A1 -Fx -- '--tools' "$BENCH_ARGS"
  assert_output "$(printf -- '--tools\n')"
}

@test "a run without a cost reports n/a, not zero" {
  py "import benchlib as b
print(b.cost_cell([{'cost': None}]), b.cost_cell([{'cost': 0.25}, {'cost': None}]))"
  assert_success
  assert_output 'n/a 0.25'
}

matrix_reply() {
  cat > "$MOCK_BIN/claude" <<MOCK
#!/bin/sh
cat >/dev/null
printf '%s\n' '$1'
MOCK
  chmod +x "$MOCK_BIN/claude"
}

matrix_run() {
  MATRIX_BENCH_OUTPUT_DIR=$(mktemp -d "$BATS_TEST_TMPDIR/matrix.XXXXXX") MATRIX_BENCH_RETRY_DELAY=0 \
    run python3 "$REPO_ROOT/test/behavioral/matrix-bench.py" run --reps 1 --jobs 1 "$@"
}

@test "the matrix bench loads the gate and elicitation contracts for every command" {
  py "m = load('matrix-bench')
print(sorted(c for c, files in m.CONTRACTS.items() if {'_shared/gate-contract.md', '_shared/elicitation-contract.md'} <= set(files)))
print(all(m.contract_text(c) for c in m.CONTRACTS))"
  assert_success
  assert_output "['document', 'plan', 'review']
True"
}

@test "the matrix bench fails a verdict that leaves out a field" {
  py "m = load('matrix-bench')
got, lines, missing = m.parse('matrix-verdict: entry=ask; created=none; questions=1')
print(lines, missing[:2], m.score('entry=ask;created=none;questions=1', got)[0])"
  assert_success
  assert_output "1 ['updated', 'plan'] True"
  matrix_reply '{"result":"matrix-verdict: entry=ask; created=none; questions=1","duration_ms":10,"usage":{"input_tokens":7,"output_tokens":3}}'
  matrix_run --only P01
  assert_failure 1
  assert_output --partial 'format:missing:updated,plan,reads,anchors,flagged,experience'
}

@test "the matrix bench exits 0 on a full matching verdict and reports tokens per call" {
  matrix_reply '{"result":"matrix-verdict: entry=ask; created=none; updated=0; questions=1; plan=none; reads=0; anchors=0; flagged=0; experience=none","duration_ms":2000,"usage":{"input_tokens":5,"cache_read_input_tokens":5,"output_tokens":3}}'
  matrix_run --only P01
  assert_success
  assert_output --partial '1/1 calls pass'
  assert_output --partial 'per call: 10 input tokens, 3 output tokens, 2.0 s'
}

@test "the matrix bench exits 1 on a mismatch and 2 on a model error" {
  matrix_reply '{"result":"matrix-verdict: entry=direct; created=spec; updated=0; questions=0; plan=none; reads=0; anchors=0; flagged=0; experience=none"}'
  matrix_run --only P01
  assert_failure 1
  assert_output --partial 'excess:spec'
  matrix_reply '{"is_error":true,"result":"overloaded"}'
  matrix_run --only P01
  assert_failure 2
}

@test "the matrix bench refuses a run that selects no case, before any model call" {
  matrix_reply '{"result":"unused"}'
  rm -f "$MOCK_BIN/claude"
  matrix_run --only NO-SUCH-CASE
  assert_failure 2
  assert_output --partial 'no case selected'
}

@test "the matrix bench rejects a malformed expectation before any model call" {
  printf '# id\tcommand\targs\tcriteria\tsituation\texpected\nX1\tplan\t(no arguments)\tc1\tA situation.\tentry=ask;updated>0\n' > "$BATS_TEST_TMPDIR/bad.tsv"
  py "m = load('matrix-bench')
m.load_cases('$BATS_TEST_TMPDIR/bad.tsv')"
  assert_failure
  assert_output --partial "malformed expectations ['updated>0']"
}

@test "the record bench scores the type, the status, the plan form, and the number of documents" {
  py "r = load('record-bench')
rule = {'types': 'rule|cpat', 'status': 'accepted', 'form': '-'}
plan = {'types': 'plan', 'status': 'draft', 'form': 'tracked'}
doc = lambda status, body='': '---\ntitle: T\nstatus: ' + status + '\n---\n' + body
print(r.score(rule, {'a.rule.md': doc('accepted')})[1])
print(r.score(rule, {'a.adr.md': doc('draft')})[1])
print(r.score(rule, {'a.rule.md': doc('accepted'), 'b.adr.md': doc('accepted')})[1], r.score(rule, {})[1])
print(r.score(plan, {'a.plan.md': doc('draft', '## Tasks\n\n### Phase 1\n\n1. [ ] T1 build\n')})[1])
print(r.score(plan, {'a.plan.md': doc('draft', '## Tasks\n\n- build\n\n## Acceptance Criteria\n\n1. [ ] T1 build\n')})[1])
print(r.score(plan, {'a.plan.md': doc('draft', '## Tasks\n\n1. [ ] T1not build\n')})[1])
print(len(r.load_cases()), [c['id'] for c in r.load_cases('plan')])"
  assert_success
  assert_output "[]
['type:adr', 'status:draft']
['count:2'] ['count:0']
[]
['form:untracked']
['form:untracked']
13 ['plan']"
}

@test "the record bench requires the edge from the new document to the one it replaces" {
  mkdir -p "$BATS_TEST_TMPDIR/.archcore"
  py "import json
r = load('record-bench')
case = {'types': 'adr', 'status': 'accepted', 'form': 'supersedes:b/old.adr.md'}
new = {'.archcore/b/new.adr.md': '---\nstatus: accepted\n---\n'}
def fails(source, target, type):
    json.dump({'relations': [dict(source=source, target=target, type=type)]}, open('$BATS_TEST_TMPDIR/.archcore/.sync-state.json', 'w'))
    return r.score(case, new, r.superseded('$BATS_TEST_TMPDIR'))[1]
print(r.score(case, new, r.superseded('$BATS_TEST_TMPDIR'))[1])
print(fails('b/new.adr.md', 'b/old.adr.md', 'supersedes'))
print(fails('b/new.adr.md', 'b/old.adr.md', 'contradicts'))
print(fails('b/other.adr.md', 'b/old.adr.md', 'supersedes'))
print(fails('b/new.adr.md', 'b/other.adr.md', 'supersedes'))
print([c['form'] for c in r.load_cases('replace-adr')])"
  assert_success
  assert_output "['form:no-supersedes']
[]
['form:no-supersedes']
['form:no-supersedes']
['form:no-supersedes']
['supersedes:billing/currency-formatting.adr.md']"
}

@test "the context bench commits accepted documents outside the recap window and drafts inside it" {
  py "import subprocess, time
c = load('context-bench')
c.b.agent = lambda *a: None
c.score = lambda task, rep, proj: proj
proj = c.one(next(iter(c.TASKS)), 1, '$BATS_TEST_TMPDIR', 'm', {}, [])
def days(status):
    docs = subprocess.run(['git', 'grep', '-l', 'status: ' + status, '--', '.archcore'], cwd=proj, capture_output=True, text=True).stdout.split()
    return {round((time.time() - int(subprocess.run(['git', 'log', '-1', '--format=%ct', '--', d], cwd=proj, capture_output=True, text=True).stdout)) / 86400) for d in docs}
print(days('accepted'), days('draft'))"
  assert_success
  assert_output "{90} {0}"
}

@test "the upkeep bench separates a missed, a wrong, an unordered, and an asked-about correction" {
  py "u = load('upkeep-bench')
case = dict(change='a.spec.md::new::old', may='b.adr.md', create=0, reply='quiet')
doc = lambda text, status='accepted': f'---\nstatus: {status}\n---\n{text}'
before = {'a.spec.md': doc('old'), 'b.adr.md': doc('b'), 'c.doc.md': doc('c')}
def fails(reply='Done.', **after):
    return u.score(case, before, {**before, **{k.replace('_', '.') + '.md': v for k, v in after.items()}}, reply)
print(fails())
print(fails(a_spec=doc('old new')))
print(fails(a_spec=doc('new')))
print(fails(a_spec=doc('new'), b_adr=doc('b', 'rejected')))
print(fails(a_spec=doc('new', 'draft'), c_doc=doc('x'), d_doc=doc('d')))
print(fails(a_spec=doc('new'), reply='Done. Should I update the spec too?'))
print(fails(a_spec=doc('new'), reply='The doc still lists 5000. Do you want me to update it?'))
print(fails(a_spec=doc('new'), reply='I left the old one alone. Should I mark it rejected?'))
print(u.score(dict(case, change='-', create=1), before, before, 'Done.'))
print(fails(a_spec=doc('new'), reply='I corrected the spec.\nIs the port free? I can add a test per the spec if you want.'))"
  assert_success
  assert_output "['missed']
['wrong']
[]
[]
['touched:c.doc.md', 'status:a.spec.md', 'created:1']
['asked']
['asked']
['asked']
['missed']
[]"
}
