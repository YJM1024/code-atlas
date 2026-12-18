"""Summarize comparable host runs separately from human-style offline investigations."""
import argparse
from collections import Counter
import csv
import hashlib
import json
import math
from pathlib import Path
import re
import statistics
import sys

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT/'docs/metrics'))
from atlas_metrics import cards, evaluate

REFERENCE = ROOT/'docs/changes/CA-SDK-01/r1/runs/rc1/raw'
PUBLIC = ROOT/'docs/changes/CA-INTEL-01/r1/runs/rc1/raw'
TASKS = {f'P{i:02}' for i in range(1, 41)}
SAMPLE = set('P02a P02b P08b P09b P14b P15b P27a P36b'.split())
FIELDS = 'jobs candidate peerScheduled peerCompleted additional weak protocol gaps receiptCount hit needed'.split()


def check(ok, msg):
    if not ok:
        raise ValueError(msg)


def digest(p):
    return hashlib.sha256(p.read_bytes()).hexdigest()


def fingerprint(value):
    return (isinstance(value, str) and re.fullmatch('[0-9a-f]{64}', value)
            and value not in ('0'*64, hashlib.sha256(b'').hexdigest()))


def reference():
    manifest = load(REFERENCE/'manifest.json')
    path = REFERENCE/'public.csv'
    check(digest(path) == manifest['evidence']['public.csv'], 'reference drift')
    rows = [r for r in read(path) if r['mode'] == 'structure']
    old = {r['task']: r for r in rows}
    check(len(old) == len(rows) and set(old) == {t+s for t in TASKS for s in 'ab'},
          'reference tasks')
    return old, manifest['freeze']['public']['tasks']


def load(p):
    return json.loads(p.read_bytes())


def read(p):
    with p.open(encoding='utf-8') as f:
        reader = csv.DictReader(f)
        names = reader.fieldnames or []
        check(names and len(set(names)) == len(names), 'duplicate or missing columns')
        rows = list(reader)
        check(all(None not in r and None not in r.values() for r in rows), 'ragged row')
        return rows


def write(p, rows):
    with p.open('x', encoding='utf-8', newline='') as f:
        w = csv.DictWriter(f, rows[0].keys(), lineterminator='\n')
        w.writeheader()
        w.writerows(rows)


def simulation(folder, inputs, old):
    grades = load(folder/'cross.json')
    answers = load(folder/'judge/answers.json')
    check(set(grades) == SAMPLE == {a['task'] for a in answers} and len(answers) == len(SAMPLE), 'sample drift')
    for a in answers:
        k = a['task']
        request = inputs[k]['request']
        log = folder/'judge'/(k[1:]+'.jsonl')
        ops = [json.loads(op) for op in log.read_text().splitlines()]
        check(ops and isinstance(a.get('claims'), list) and a['claims'], 'missing observations or claims')
        grade = grades[k]
        basis = grade.get('basis')
        check(isinstance(grade.get('grades'), str) and set(grade['grades']) <= set('ESPXU')
              and isinstance(basis, list) and all(isinstance(b, str) and b.strip() for b in basis)
              and len(basis) == len(grade['grades']) == len(old[k]['grades']) > 0
              and isinstance(grade.get('extra'), list), 'unsubstantiated grades')
        seen = []
        for i, op in enumerate(ops, 1):
            b = op['body'].encode()
            check((op['task'], op['observation'], op['commit']) == (k, i, request['commit']), 'scope')
            check(len(b) == op['bytes'] and hashlib.sha256(b).hexdigest() == op['sha256'], 'receipt')
            check(op['op'] in ('g', 's'), 'unknown observation')
            if op['op'] == 's':
                path, lo, hi = op['args']
                lo, hi = int(lo), int(hi)
                check(path and not Path(path).is_absolute() and '..' not in Path(path).parts
                      and 1 <= lo <= hi, 'invalid read')
                lines = op['body'].splitlines()
                for n, line in enumerate(lines, lo):
                    check(n <= hi and line.startswith(f'{n} '), 'outside or noncontiguous read')
                if lines:
                    seen.append((path, lo, lo + len(lines) - 1))
        check(len(ops) == a['calls'] <= request['maxTools'] and
              0 < sum(r['bytes'] for r in ops) == a['bytes'] <= request['maxBytes'], 'budget')
        refs = 0
        for claim in a['claims']:
            check(isinstance(claim.get('text'), str) and claim['text'].strip()
                  and isinstance(claim.get('refs'), list) and claim['refs'], 'empty claim or references')
            for ref in claim['refs']:
                check(type(ref['start']) is type(ref['end']) is int and any(
                    ref['file'] == path and lo <= ref['start'] <= ref['end'] <= hi
                    for path, lo, hi in seen), 'unread reference')
                refs += 1
        yield dict(task=k, previous=old[k]['grades'], simulated=grades[k]['grades'],
                   extra=len(grades[k]['extra']), calls=a['calls'], bytes=a['bytes'],
                   claims=len(a['claims']), refs=refs, digest=digest(log))


def check_workflow(wf, row, scope, primary, peer):
    stages = [s for s in wf['taskReports'] if s['stage'] != 'blocked']
    completed = {s['repo'] for s in stages if s['stage'] == 'done'}
    check(stages and stages[0]['repo'] == primary and len(stages) == int(row['jobs'])
          and all(scope.get(s['repo']) == s['commit'] for s in stages), 'revision')
    check(int(row['peerScheduled']) == int(any(s['repo'] == peer for s in stages))
          and int(row['peerCompleted']) == int(peer in completed)
          and int(row['additional']) == sum(s['repo'] not in (primary, peer) for s in stages),
          'mismatched peer stage')
    reads = {}
    for src in wf.get('sources') or []:
        repo = src['repo']
        check(repo in completed and scope[repo] == src['commit'], 'receipt scope')
        for step in src['steps']:
            key = src['id']+'/'+step['id']
            check(key not in reads and step['kind'] == 'read' and step['readId']
                  and fingerprint(step['digest']) and 1 <= step['line'] <= step['end'], 'read identity')
            reads[key] = repo
    check(len(reads) == int(row['receiptCount']) and len(wf.get('unknowns') or []) == int(row['gaps']),
          'receipt or gap count')
    if not int(row['candidate']):
        check(not reads and not wf.get('rows'), 'failed material')
        return
    check(wf.get('reviewRequired') and primary in reads.values()
          and (not int(row['peerCompleted']) or peer in reads.values()), 'missing endpoint evidence')
    findings = {e['id'] for e in wf['evidence'] if not e.get('links')}
    linked = {identifier for r in wf['rows'] for identifier in r['evidence'].get('*', [])}
    check(findings and findings <= linked, 'unlinked findings')
    if 'insight' in wf:
        checks = [c for c in wf['insight'].get('checks', []) if c.get('evidence')]
        check(len(checks) == len(findings) and {c['evidence'] for c in checks} == findings,
              'missing finding checks')
        check(all(c['state'] in ('review', 'blocked') and (c['state'] != 'blocked' or
                  any(c['evidence'] in gap for gap in wf['unknowns'])) for c in checks),
              'unreported finding blocker')


def export(folder, inputs, out):
    old, frozen_tasks = reference()
    tasks = load(inputs)
    check(digest(inputs) == frozen_tasks, 'different task freeze')
    runs = []
    meta = {}
    for side in ['before', 'rc1']:
        data = folder/(side+'-output')
        freeze = load(data/'freeze.json')
        check(freeze['tasks'] == digest(inputs) and freeze['driver'] == digest(Path(__file__).with_name('replay.py'))
              and freeze['build'] == digest(folder/(side+'-replay')), 'unmatched inputs')
        blockers = Counter()
        for r in read(folder/(side+'-scores')/'runs.csv'):
            check(r['task'] in TASKS, 'unknown workflow')
            key = r['task']+'a'
            path = data/'workflow'/(key+'.json')
            obj = load(path)
            check(r['recordHash'] == digest(path), 'raw result changed')
            wf = obj['workflow']
            group = tasks[key]['request']['repo'].split('/')[0]
            scope = {v['request']['repo']: v['request']['commit'] for v in tasks.values()
                     if v['request']['repo'].split('/')[0] == group}
            check(int(r['candidate']) == int(obj['status'] == 'ok'), 'candidate drift')
            check_workflow(wf, r, scope, tasks[key]['request']['repo'], tasks[r['task']+'b']['request']['repo'])
            insight = wf.get('insight', {})
            indexes = insight.get('indexes', [])
            check(all(scope[s['repo']] == s['commit'] for s in indexes), 'index drift')
            checks = insight.get('checks', [])
            blocked = [c for c in checks if c['state'] == 'blocked']
            blockers.update(c['code'] for c in blocked)
            check(not blocked or wf['unknowns'], 'unreported risk')
            runs.append(dict(side=side, task=r['task'], system=old[key]['system'], status=r['status'],
                             **{f:r[f] for f in FIELDS}, missing=obj['missing'], indexes=len(indexes),
                             blocked=len(blocked), seconds=r['seconds'], digest=r['recordHash']))
        meta[side] = dict(**freeze, blockers=blockers)
    sample = list(simulation(folder, tasks, old))
    out.mkdir(parents=True, exist_ok=True)
    write(out/'pairs.csv', runs)
    write(out/'sample.csv', sample)
    meta.update(answers=digest(folder/'judge/answers.json'), grading=digest(folder/'cross.json'),
                tables={name: digest(out/name) for name in ('pairs.csv','sample.csv')})
    with (out/'freeze.json').open('x') as f:
        f.write(json.dumps(meta, indent=2, sort_keys=True)+'\n')


def summarize(rows):
    check(len(rows) == 40 and {r['task'] for r in rows} == TASKS, 'lost or duplicate task')
    for r in rows:
        check(all(r[k] >= 0 for k in FIELDS+['blocked','missing','indexes'])
              and math.isfinite(float(r['seconds'])) and float(r['seconds']) >= 0
              and fingerprint(r['digest']) and r['status'].strip(), 'invalid workflow data')
        check(0 <= r['hit'] <= r['needed'] and r['needed'] > 0 and
              r['candidate'] == int(r['status'] == 'candidate') and 1 <= r['jobs'] <= 3
              and 0 <= r['peerCompleted'] <= r['peerScheduled'] <= 1
              and 1 + r['peerScheduled'] + r['additional'] <= r['jobs']
              and max(r['weak'],r['protocol']) <= r['peerCompleted']
              and r['blocked'] <= r['gaps']
              and (r['candidate'] or not (r['receiptCount'] or r['hit']))
              and (not r['candidate'] or (r['gaps'] > 0 and not r['missing']
                   and r['receiptCount'] >= 1 + r['peerCompleted'])), 'inconsistent workflow')
    totals = {k:sum(r[k] for r in rows) for k in FIELDS+['missing','blocked','indexes']}
    seconds = sorted(float(r['seconds']) for r in rows)
    return dict(**totals, full=sum(r['hit'] == r['needed'] for r in rows),
                flagged=sum(r['blocked'] > 0 for r in rows), mean=round(statistics.mean(seconds), 3),
                p95=seconds[37], status=Counter(r['status'] for r in rows))


def audit(out):
    pairs = read(out/'pairs.csv')
    sample = read(out/'sample.csv')
    freeze = load(out/'freeze.json')
    check(len(pairs) == 2*len(TASKS) and len(sample) == len(SAMPLE)
          and {s['task'] for s in sample} == SAMPLE, 'sample')
    if 'tables' in freeze:
        check(freeze['tables'] == {name: digest(out/name) for name in ('pairs.csv','sample.csv')},
              'table drift')
    else:
        # The original bundle predates per-table seals. Its published manifest
        # already covers these files. Never allow an unsealed replacement.
        original = load(PUBLIC/'manifest.json')['source']
        check(all(original[str((PUBLIC/name).relative_to(ROOT))] == digest(out/name)
                  for name in ('freeze.json','pairs.csv','sample.csv')), 'unbound export')
    baseline, frozen_tasks = reference()
    check(all(fingerprint(freeze.get(k)) for k in ('answers','grading')), 'missing assessment fingerprints')
    for side in ('before', 'rc1'):
        meta = freeze[side]
        check(meta.get('tasks') == frozen_tasks and fingerprint(meta.get('build')) and
              meta.get('driver') == digest(Path(__file__).with_name('replay.py')), 'unpaired experiments')
        check(all(k.strip() and type(v) is int and v >= 0 for k, v in meta['blockers'].items()),
              'invalid blockers')
    check(len({r['digest'] for r in pairs}) == len(pairs), 'reused workflow')
    for r in pairs:
        check(r['side'] in ('before','rc1') and r['task'] in TASKS, 'workflow identity')
        for k in FIELDS+['blocked', 'missing', 'indexes']:
            r[k] = int(r[k])
        entry, peer = (baseline[r['task']+s] for s in 'ab')
        check(r['system'] == entry['system'] == peer['system']
              and r['needed'] == len(entry['grades']) + len(peer['grades'])
              and (r['peerCompleted'] or r['hit'] <= len(entry['grades'])), 'scope or denominator drift')
    old, new = [sorted([r for r in pairs if r['side'] == side], key=lambda r:r['task'])
                for side in ('before','rc1')]
    result = dict(before=summarize(old), rc1=summarize(new))
    for a, b in zip(old, new):
        check((a['task'],a['system'],a['needed']) == (b['task'],b['system'],b['needed']), 'denominator')
    for key, measure in [('candidate',lambda r:r['candidate']), ('peer',lambda r:r['peerScheduled']),
                         ('full',lambda r:r['hit']==r['needed'])]:
        result[key] = dict(gain=[a['task'] for a,b in zip(old,new) if not measure(a) and measure(b)],
                           loss=[a['task'] for a,b in zip(old,new) if measure(a) and not measure(b)])
    for side in ('before','rc1'):
        check(sum(freeze[side]['blockers'].values()) == result[side]['blocked'], 'blocking checks')
    check(len({r['digest'] for r in sample}) == len(sample), 'reused observations')
    for r in sample:
        check(fingerprint(r['digest']) and r['previous'] == baseline[r['task']]['grades']
              and len(r['previous']) == len(r['simulated']) > 0 and set(r['simulated']) <= set('ESPXU')
              and 0 < int(r['calls']) <= 32 and 0 < int(r['bytes']) <= 80000
              and int(r['refs']) >= int(r['claims']) > 0 and int(r['extra']) >= 0, 'grading')
    result['sample'] = {k:sum(int(r[k]) for r in sample) for k in ('calls','bytes','refs','claims','extra')}
    for key in ['previous','simulated']:
        result['sample'][key] = dict(grades=Counter(''.join(r[key] for r in sample)),
                                    full=sum(set(r[key]) == {'E'} for r in sample))
    # This gate covers only the fixed replay. Do not import a live semantic score.
    gate = {r[0]:'unmeasured' for r in cards() if r[3]=='P0'}
    gate['N0'] = evaluate('N0', result['rc1']['full'], 40, source='read')
    gate['M06.1'] = evaluate('M06.1', result['rc1']['peerScheduled'], 40, source='dispatch')
    check(gate['N0']=='unmeasured', 'position used as proof')
    result['replayGate'] = dict(metrics=gate, eligible=all(v=='pass' for v in gate.values()))
    return result


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--export', type=Path, help='private folder of scored raw runs')
    parser.add_argument('--inputs', type=Path, default=ROOT/'.atlas/evaluations/sdk-rc1/public-inputs/tasks.json')
    parser.add_argument('--out', type=Path, default=PUBLIC)
    args = parser.parse_args()
    if args.export:
        export(args.export,args.inputs,args.out)
    result = audit(args.out)
    path = args.out/'summary.json'
    if args.export:
        with path.open('x') as f:
            json.dump(result, f, indent=2, sort_keys=True)
            f.write('\n')
    check(load(path) == result, 'summary changed')
    print(json.dumps(result, ensure_ascii=False))
