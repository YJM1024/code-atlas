"""Isolated scoring stage. Requires both frozen, independently stored input and oracle digests.
No scoring imports are allowed in the SDK worker or the product host.
"""
import argparse
import csv
from collections import Counter
from concurrent.futures import ThreadPoolExecutor
import itertools
import json
import os
from pathlib import Path
import sys
import time

from trial import inputs, FROZEN, UNSEEN, sha
from bench import check_quota, read_key
from agent import encoded, verify
from review import original, candidate, checked, judge, overlap, check_record, RUBRIC, GRADES, ORACLE
from report import meter, aggregate, paired

HOLDOUT = '3f71bdefbe36015c2b57ea65c7fde48f33d6f91ebf915e91169a7a3759c228f6'
PUBLIC = ('m21', 'text', 'structure')
NEW = ('structure', 'repeat2', 'repeat3')
NAMES = dict(findings='findings', externalCalls='external_calls', configurationRefs='configuration_refs',
             discoveredTargets='discovered_targets', unresolvedItems='unresolved_items')
BASE_TOOLS = {'search', 'read', 'files'}
SCHEMA = ('input', 'output', 'cached', 'write', 'reasoning')


def validated(row, task, source, mode):
    """Rebuild raw receipts before the first grading request and every export."""
    data = row['report']
    if data['calls'] > 32 or data['bytes'] > 80000 or data['turns'] > 10:
        raise ValueError('limit')
    events = data['observations'] or []
    usage = data['usage'] or []
    if data['turns'] != len(usage):
        raise ValueError('missing usage')
    expected = meter(usage)['usd']
    if expected is not None and (data['cost'] is None or abs(data['cost']-expected) > 1e-6):
        raise ValueError('charge')
    out = dict(status=row['status'], seconds=row['seconds'], usage=usage, events=events, sources={})
    if row['status'] != 'ok':
        if data.get('findings') or data.get('sources'):
            raise ValueError('failed material')
        return out
    if data['calls'] != len(events) or data['bytes'] != sum(e['bytes'] for e in events):
        raise ValueError('trace')
    for index, e in enumerate(events, 1):
        if index != e['n'] or mode == 'text' and e['action'] not in BASE_TOOLS:
            raise ValueError('trace contamination')
        if e['action'] == 'read' and e.get('end'):
            path = e['file']
            lines = source(path)
            b = (f'r{index} {path}\n'+''.join(f'{n} {lines[n-1]}\n'
                         for n in range(e['start'], e['end']+1))).encode()
            if sha(b) != e['hash'] or len(b) != e['bytes']:
                raise ValueError('read integrity')
    out['report'] = {name: data[k] for k, name in NAMES.items()}
    out['sources'] = verify(out['report'], events)
    receipts = {k: {field: e[field] for field in ('file', 'start', 'end', 'hash')}
                for k, e in out['sources'].items()}
    if receipts != data['sources']:
        raise ValueError('invented source')
    return out


def comparison(tasks, collector, reviewer):
    engines = sorted({r['mode'] for r in collector})
    groups = {k: sorted((r for r in collector if r['mode'] == k), key=lambda r: r['task']) for k in engines}
    if len(engines) != 3 or len(collector) != 240 or any({r['task'] for r in g} != set(tasks) for g in groups.values()):
        raise ValueError('unpaired runs')

    def summarize(rows):
        vals = aggregate(rows)
        vals.pop('toolLimit')
        vals['limit'] = sum(r['calls'] >= (16 if r['mode'] == 'm21' else 32) for r in rows)
        vals['navigationTasks'] = sum(r['navigation'] > 0 for r in rows)
        vals['navigationCalls'] = sum(r['navigation'] for r in rows)
        vals['calls'] = sum(r['calls'] for r in rows)
        return vals

    results = dict(totals={k: summarize(g) for k, g in groups.items()}, review=reviewer,
                   sides={s: {k: summarize([r for r in g if r['task'].endswith(s)]) for k, g in groups.items()}
                          for s in ('a', 'b')},
                   paired={a+'-'+b: paired(groups[a], groups[b]) for a, b in itertools.combinations(engines, 2)},
                   systems={s: {k: summarize([r for r in g if r['system'] == s]) for k, g in groups.items()}
                            for s in sorted({r['system'] for r in collector})})
    if set(engines) == set(NEW):
        columns = list(zip(*(groups[k] for k in engines)))
        results['stability'] = dict(sameRatings=sum(len({r['grades'] for r in c}) == 1 for c in columns),
                                    alwaysFull=sum(all(set(r['grades']) == {'E'} for r in c) for c in columns),
                                    equalFacts=sum(len(set(x)) == 1 for c in columns
                                                   for x in zip(*(r['grades'] for r in c))))
    return results


def main():
    os.umask(0o077)
    ap = argparse.ArgumentParser()
    for flag in ('root','tasks','oracle','mirrors','prior','flow','env-file','out'):
        ap.add_argument('--'+flag, type=Path, required=flag in ('root','tasks','oracle','mirrors'))
    ap.add_argument('--grade', action='store_true')
    ap.add_argument('--watch', action='store_true')
    ap.add_argument('--partial', action='store_true')
    a = ap.parse_args()
    tasks, stamp = inputs(a.tasks)
    if json.loads((a.root/'freeze.json').read_text())['tasks'] != stamp:
        raise ValueError('task digest')
    raw = a.oracle.read_bytes()
    if sha(raw) != (ORACLE if stamp == FROZEN else HOLDOUT):
        raise ValueError('oracle digest')
    reference = json.loads(raw)
    modes = PUBLIC if stamp == FROZEN else NEW
    dest = a.root/'reviews'
    dest.mkdir(exist_ok=True)
    key = read_key(a.env_file) if a.grade else None
    if a.grade and not key:
        raise ValueError('missing credential')

    def path(n, mode):
        folder = a.prior/'run'/'sdk' if mode == 'm21' else a.root/mode
        return folder/(n+'.json')

    def review(name):
        task, refs = tasks[name], reference[name]
        request = task['request']
        directory = (a.mirrors/task['mirror']).resolve()
        if not directory.is_relative_to(a.mirrors.resolve()):
            raise ValueError('directory')
        def source(file):
            return original(directory, request['commit'], file)
        evidence = []
        for i, f in enumerate(refs, 1):
            if f['repo'] != request['repo']:
                raise ValueError('scope')
            lines = source(f['file'])
            if not 1 <= f['line'] <= f['end'] <= len(lines):
                raise ValueError('reference')
            # Give adjacent annotation/branch lines to the judge as context, never to workers.
            span = range(max(1,f['line']-2), min(len(lines), f['end']+2)+1)
            evidence.append(dict(id=i, claim=f['claim'], file=f['file'],
                                 code='\n'.join(f'{j} {lines[j-1]}' for j in span)))
        payload = dict(question=request['question'], reference=evidence)
        order = list(itertools.permutations(modes))[int(sha((stamp+name).encode()),16) % 6]
        records = {}
        for tag, mode in zip('ABC', order):
            data = path(name, mode).read_bytes()
            row = json.loads(data)
            if mode == 'm21':
                check_record(row, request, source)
                record = row
            else:
                record = validated(row, task, source, mode)
            records[tag] = mode, record, sha(data)
            payload[tag] = candidate(record, refs)
        dst = dest/(name+'.json')
        if not dst.exists():
            if not a.grade:
                return [], None
            answer = judge(payload, key)
            with dst.open('xb') as f:
                f.write(encoded(answer))
        blob = dst.read_bytes()
        answer = json.loads(blob)
        if answer.get('status') != 'completed' or answer['prompt'] != sha(encoded([RUBRIC, GRADES, payload])):
            raise ValueError('stale review '+name)
        verdict = checked(payload, json.loads(answer['raw']))
        rows = []
        for tag, (mode, r, fingerprint) in records.items():
            ev = r['events']
            reads = [e for e in ev if e['action']=='read' and e.get('end')]
            grades = ''.join(g['mark'] for g in verdict[tag]['grades'])
            if r['status'] != 'ok' and set(grades) != {'U'}:
                raise ValueError('credit for failure')
            calls = len(ev) if mode == 'm21' else json.loads(path(name,mode).read_bytes())['report']['calls']
            rows.append(dict(task=name, system=sha(request['repo'].split('/')[0].encode())[:8],
                         mode=mode, status=r['status'], grades=grades, extra=len(verdict[tag]['extra']),
                         calls=calls, navigation=sum(e['action'] not in BASE_TOOLS for e in ev),
                         reads=len(reads), readHits=sum(any(overlap(e,f) for e in reads) for f in refs),
                         citedHits=len({x for s in payload[tag]['sentences'] for x in s['cites']}),
                         seconds=round(r['seconds'],4), **meter(r['usage']),
                         recordHash=fingerprint, reviewHash=sha(blob)))
        return rows, answer['usage']

    pending = set(tasks)
    results, charges = [], []
    with ThreadPoolExecutor(max_workers=3) as pool:
        while pending:
            check_quota(a.flow)
            batch = sorted(n for n in pending if all(path(n,m).exists() for m in modes))[:3]
            if not batch:
                if a.partial:
                    break
                if not a.watch or (a.root/'stop').exists():
                    raise ValueError('incomplete runs')
                time.sleep(18)
                continue
            for rows, usage in pool.map(review, batch):
                results.extend(rows)
                if usage is not None:
                    charges.append(usage)
            pending.difference_update(batch)
            if len(pending)%10 == 0:
                print('remaining',len(pending),flush=True)
    check_quota(a.flow)
    print('validated', len(tasks)-len(pending), 'graded',len(charges))
    if a.out:
        if pending or len(charges)!=80:
            raise ValueError('missing ratings')
        results.sort(key=lambda x:(x['task'],x['mode']))
        report = comparison(tasks, results, meter(charges))
        a.out.mkdir(exist_ok=True, parents=True)
        with (a.out/'runs.csv').open('x',newline='') as f:
            writer=csv.DictWriter(f, fieldnames=list(results[0]), lineterminator='\n')
            writer.writeheader()
            writer.writerows(results)
        with (a.out/'scores.json').open('x') as f:
            json.dump(report,f,indent=2)
            f.write('\n')


if __name__ == '__main__':
    main()
