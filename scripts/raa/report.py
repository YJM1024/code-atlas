"""Rebuild the paired scorecard, without calling a model or reading credentials."""
import argparse
from collections import Counter, defaultdict
import csv
from itertools import combinations
import json
import math
from pathlib import Path
import random
import statistics as stats
from agent import ENGINES, digest, encoded
from review import load, blind, checked, overlap, MARKS, RUBRIC, GRADES

TOKENS = ('input', 'cached', 'write', 'output', 'reasoning')


def rate(u):
    ordinary = u['input'] - u['cached'] - u['write']
    if ordinary < 0 or any(u[x] < 0 for x in TOKENS) or u['output'] < u['reasoning']:
        raise ValueError('bad meter')
    return (2*ordinary + 0.1*u['cached'] + 2.5*u['write'] + 10*u['output']) / 1_000_000


def meter(rows):
    if not rows:
        return dict.fromkeys((*TOKENS, 'usd'))
    total = {field: sum(row[field] for row in rows) for field in TOKENS}
    total['usd'] = round(sum(map(rate, rows)), 7)
    return total


def aggregate(group):
    counts = Counter(''.join(x['grades'] for x in group))
    n = len(group)
    denominator = sum(counts.values())
    times = sorted(x['seconds'] for x in group)
    known = [r for r in group if r['usd'] is not None]
    cost = sum(r['usd'] for r in known)
    complete = sum(set(r['grades']) == {'E'} for r in group)
    pairs = defaultdict(list)
    for r in group:
        pairs[r['task'][:-1]].append(set(r['grades']) == {'E'})
    return dict(tasks=n, full=complete, paired=sum(len(v) == 2 and all(v) for v in pairs.values()),
                facts=denominator, **{k: counts[k] for k in MARKS},
                supported=round(100*counts['E']/denominator, 2),
                correct=round(100*(counts['E']+counts['S'])/denominator, 2),
                extra=sum(x['extra'] for x in group),
                readHits=sum(x['readHits'] for x in group), citedHits=sum(x['citedHits'] for x in group),
                status=dict(Counter(x['status'] for x in group)),
                receipts=sum(x['reads'] for x in group),
                toolLimit=sum(x['calls'] == 16 for x in group),
                mean=round(stats.mean(times), 3), median=round(stats.median(times), 3),
                p95=times[math.ceil(n*.95)-1],
                missing=n-len(known), knownUsd=round(cost, 7) if known else None,
                meanUsd=round(cost/n, 7) if len(known) == n else None,
                usdPerE=round(cost/counts['E'], 7) if counts['E'] and len(known) == n else None,
                **{t: sum(r[t] for r in known) if known else None for t in TOKENS})


def paired(left, right):
    if [r['task'] for r in left] != [r['task'] for r in right]:
        raise ValueError('unpaired')
    tasks, systems = defaultdict(int), defaultdict(lambda: [0, 0])
    for a, b in zip(left, right):
        d = a['grades'].count('E') - b['grades'].count('E')
        tasks[a['task'][:-1]] += d
        systems[a['system']][0] += d
        systems[a['system']][1] += len(a['grades'])
    # Preserve dependence between repositories, questions and facts of the same system.
    rng = random.Random(19)
    deltas = []
    for _ in range(10000):
        replicate = rng.choices(list(systems.values()), k=len(systems))
        deltas.append(100*sum(v[0] for v in replicate)/sum(v[1] for v in replicate))
    deltas.sort()
    return dict(wins=sum(d > 0 for d in tasks.values()), draws=sum(d == 0 for d in tasks.values()),
                losses=sum(d < 0 for d in tasks.values()),
                delta=sum(tasks.values()), cluster95pp=[round(deltas[i], 2) for i in (249, 9749)])


def adjudicate(cells, name, tag, review_hash, changes):
    marks = list(cells)
    for i, old in enumerate(cells, 1):
        edit = changes.pop((name, tag, i), None)
        if not edit:
            continue
        if (edit['reviewHash'] != review_hash or old != edit['before'] or
                edit['after'] not in list(MARKS) or not edit['basis'].strip()):
            raise ValueError('stale adjudication')
        marks[i-1] = edit['after']
    return ''.join(marks)


def calculate(root, mirrors, decisions=()):
    changes = {(d['task'], d['tag'], d['fact']): d for d in decisions}
    if len(changes) != len(decisions):
        raise ValueError('duplicate decision')
    tasks, oracle = load(root)
    rows, review_usage = [], []
    for name, task in tasks.items():
        payload, order = blind(root, mirrors, name, task, oracle[name])
        raw = (root/'review'/(name+'.json')).read_bytes()
        rating = json.loads(raw)
        if rating['prompt'] != digest(encoded([RUBRIC, GRADES, payload])) or rating['status'] != 'completed':
            raise ValueError('unverified grading '+name)
        review_usage.append(rating['usage'])
        verdict = checked(payload, json.loads(rating['raw']))
        for tag, engine in sorted(order.items(), key=lambda item: item[1]):
            data = (root/'run'/engine/(name+'.json')).read_bytes()
            r = json.loads(data)
            marked = verdict[tag]
            marks = ''.join(c['mark'] for c in marked['grades'])
            initial = marks
            marks = adjudicate(initial, name, tag, digest(raw), changes)
            if r['status'] != 'ok' and set(marks) != {'U'}:
                raise ValueError('credit for failed run')
            events = r['events']
            reads = [e for e in events if e['action'] == 'read' and e.get('end')]
            hits = sum(any(overlap(e, ref) for e in reads) for ref in oracle[name])
            cited = {k for s in payload[tag]['sentences'] for k in s['cites']}
            rows.append(dict(task=name, system=task['request']['repo'].split('/')[0], engine=engine,
                             status=r['status'], errors='|'.join(r['errors']), initial=initial, grades=marks,
                             extra=len(marked['extra']), readHits=hits, citedHits=len(cited),
                             calls=len(events), reads=len(reads), observedBytes=sum(x['bytes'] for x in events),
                             seconds=r['seconds'], usageRecords=len(r['usage']), **meter(r['usage']),
                             recordHash=digest(data), reviewHash=digest(raw)))
    if changes:
        raise ValueError('unused decisions')
    return rows, meter(review_usage)


def summary(rows, review_usage):
    if len(rows) != 240 or len({(r['task'], r['engine']) for r in rows}) != 240:
        raise ValueError('missing or duplicate run')
    groups = {k: [r for r in rows if r['engine'] == k] for k in ENGINES}
    totals = {k: aggregate(v) for k, v in groups.items()}
    if any(v['facts'] != 131 or v['tasks'] != 80 for v in totals.values()):
        raise ValueError('denominator')
    return dict(engines=totals, reviewer=review_usage,
                initial={k: aggregate([dict(r, grades=r['initial']) for r in v]) for k, v in groups.items()},
                sides={s: {k: aggregate([r for r in v if r['task'].endswith(s)]) for k, v in groups.items()}
                       for s in ('a', 'b')},
                systems={s: {k: aggregate([r for r in v if r['system'] == s]) for k, v in groups.items()}
                         for s in sorted({r['system'] for r in rows})},
                paired={f'{a}-{b}': paired(groups[a], groups[b]) for a, b in combinations(ENGINES, 2)})


def main():
    ap = argparse.ArgumentParser()
    for flag in ('root', 'mirrors', 'out'):
        ap.add_argument('--'+flag, type=Path, required=True)
    ap.add_argument('--decisions', type=Path, help='optional anonymous, hash-bound second reads')
    args = ap.parse_args()
    decisions = json.loads(args.decisions.read_bytes()) if args.decisions else []
    rows, review_usage = calculate(args.root, args.mirrors, decisions)
    result = summary(rows, review_usage)
    args.out.mkdir(parents=True, exist_ok=True)
    with (args.out/'runs.csv').open('x', newline='', encoding='utf8') as f:
        writer = csv.DictWriter(f, fieldnames=list(rows[0]), lineterminator='\n')
        writer.writeheader()
        writer.writerows(rows)
    with (args.out/'scores.json').open('x') as f:
        json.dump(result, f, ensure_ascii=False, indent=2)
        f.write('\n')
    print(json.dumps(result['engines'], ensure_ascii=False, indent=2))


if __name__ == '__main__':
    main()
