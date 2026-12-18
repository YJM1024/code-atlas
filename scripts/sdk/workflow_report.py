"""Audit the full workflow separately from isolated per-repository recall."""
from collections import Counter
import argparse
import csv
import json
from pathlib import Path
import statistics
from trial import inputs, sha, FROZEN
from review import ORACLE, original


def inspect(raw, tasks, task_id, necessary, mirrors):
    t = tasks[task_id]
    primary = t['request']['repo']
    peer = tasks[task_id[:-1]+'b']['request']['repo']
    pool = {x['request']['repo']: x for x in tasks.values() if
            x['request']['repo'].split('/')[0] == primary.split('/')[0]}
    result = json.loads(raw)
    wf = result['workflow']
    stages = wf.get('taskReports') or []
    launched = [s for s in stages if s['stage'] != 'blocked']
    if len(launched) > 3 or (launched and launched[0]['repo'] != primary):
        raise ValueError('scope/budget')
    for s in launched:
        if pool[s['repo']]['request']['commit'] != s['commit']:
            raise ValueError('source drift')
    received = [s['repo'] for s in launched if s['stage'] == 'done']
    positions = {}
    for origin in wf.get('sources') or []:
        repo = origin['repo']
        if origin['commit'] != pool[repo]['request']['commit'] or repo not in received:
            raise ValueError('source drift')
        directory = (mirrors/pool[repo]['mirror']).resolve()
        if not directory.is_relative_to(mirrors.resolve()):
            raise ValueError('unexpected path')
        for s in origin['steps']:
            lines = original(directory, origin['commit'], s['file'])
            data = (s['readId']+' '+s['file']+'\n'+''.join(
                f'{n} {lines[n-1]}\n' for n in range(s['line'], s['end']+1))).encode()
            if sha(data) != s['digest']:
                raise ValueError('read mismatch')
            positions[origin['id']+'/'+s['id']] = (repo, s)
    edges = Counter()
    for ev in wf.get('evidence') or []:
        for link in ev.get('links') or []:
            if not all(x.split('/')[0] in ev['sources'] for x in [link['from'],link['to']]):
                raise ValueError('endpoints outside evidence')
            left, right = [positions[link[k]][0] for k in ('from','to')]
            if {left, right} == {primary, peer}:
                edges['weak' if '共享符号' in link['detail'] else 'protocol'] += 1
    hits = sum(any(repo == f['repo'] and s['file'] == f['file'] and s['line'] <= f['end']
                   and s['end'] >= f['line'] for repo,s in positions.values()) for f in necessary)
    ok = result['status']=='ok'
    if ok and not wf.get('reviewRequired'):
        raise ValueError('unreviewed candidate')
    if not ok and (positions or wf.get('rows')):
        raise ValueError('published failed material')
    return dict(task=task_id[:-1], status='candidate' if ok else
                ((stages[-1].get('code') if stages else '') or result['status']),
                jobs=len(launched), candidate=int(ok), peerScheduled=int(any(s['repo']==peer for s in launched)),
                peerCompleted=int(peer in received), additional=sum(s['repo'] not in (primary,peer) for s in launched),
                weak=int(edges['weak']>0), protocol=int(edges['protocol']>0), gaps=len(wf.get('unknowns') or []),
                receiptCount=len(positions), hit=hits, needed=len(necessary),
                seconds=round(result['seconds'],3), measuredUSD=round(sum(s['cost'] for s in launched if s.get('cost') is not None),7),
                unknownCost=sum(s.get('cost') is None for s in launched), recordHash=sha(raw))


def summarize(rows):
    if len(rows)!=40 or {r['task'] for r in rows}!={f'P{i:02}' for i in range(1,41)}:
        raise ValueError('missing workflow')
    for row in rows:
        if not (0 <= row['hit'] <= row['needed'] and 0 <= row['jobs'] <= 3
                and row['peerCompleted'] <= row['peerScheduled'] <= 1
                and row['candidate'] == int(row['status']=='candidate')
                and (row['candidate'] or not (row['receiptCount'] or row['hit']))):
            raise ValueError('inconsistent workflow record')
    totals = {k: sum(r[k] for r in rows) for k in
              ('jobs','candidate','peerScheduled','peerCompleted','additional','weak','protocol',
               'receiptCount','hit','needed','unknownCost')}
    return dict(**totals, fullHits=sum(r['hit']==r['needed'] for r in rows),
                pending=sum(r['candidate'] and r['gaps']>0 for r in rows),
                knownUSD=round(sum(r['measuredUSD'] for r in rows),7),
                mean=round(statistics.mean(r['seconds'] for r in rows),3),
                p95=sorted(r['seconds'] for r in rows)[37],
                status=dict(Counter(r['status'] for r in rows)))


def main():
    parser = argparse.ArgumentParser()
    for name in ('root','tasks','oracle','mirrors','out'):
        parser.add_argument('--'+name, type=Path, required=True)
    a = parser.parse_args()
    tasks, stamp = inputs(a.tasks)
    if stamp != FROZEN or sha(a.oracle.read_bytes()) != ORACLE:
        raise ValueError('wrong corpus')
    oracle = json.loads(a.oracle.read_bytes())
    if json.loads((a.root/'freeze.json').read_bytes())['tasks'] != stamp:
        raise ValueError('wrong trial')
    rows = [inspect((a.root/'workflow'/(n+'.json')).read_bytes(), tasks, n,
                   oracle[n]+oracle[n[:-1]+'b'], a.mirrors) for n in tasks if n.endswith('a')]
    report = summarize(rows)
    a.out.mkdir(exist_ok=True, parents=True)
    with (a.out/'runs.csv').open('x', newline='') as f:
        w=csv.DictWriter(f,fieldnames=list(rows[0]),lineterminator='\n')
        w.writeheader()
        w.writerows(rows)
    with (a.out/'scores.json').open('x') as f:
        json.dump(report,f,indent=2)
        f.write('\n')
    print(report)


if __name__ == '__main__':
    main()
