"""Recompute M27 aggregate tables from the redacted evidence, entirely offline."""
import argparse
import csv
import hashlib
from pathlib import Path
import json
import re
from score import comparison, PUBLIC, NEW, SCHEMA
from workflow_report import summarize
from report import rate


def load(folder, tag):
    with (folder/(tag+'.csv')).open(encoding='utf-8') as f:
        rows = list(csv.DictReader(f))
    metrics = json.loads((folder/(tag+'.json')).read_text())
    for r in rows:
        for k, v in r.items():
            if k.endswith('Hash'):
                if not re.fullmatch('[a-f0-9]{64}', v):
                    raise ValueError('missing hash')
            elif k in ('task', 'system', 'mode', 'grades', 'status'):
                continue
            elif k in ('seconds', 'usd', 'measuredUSD'):
                r[k] = float(v) if v else None
            else:
                r[k] = int(v) if v else None
    return rows, metrics


def verify(rows, public, recorded):
    modes = PUBLIC if public else NEW
    names = {('P' if public else 'H')+f'{i:02}{side}' for i in range(1,41) for side in 'ab'}
    grouped = {}
    for r in rows:
        if r['mode'] not in modes or not re.fullmatch('[ESPXU]+',r['grades']):
            raise ValueError('invalid mode or rating')
        if r['status'] != 'ok' and set(r['grades']) != {'U'}:
            raise ValueError('reward on failure')
        same = (r['system'],len(r['grades']),r['reviewHash'])
        if grouped.setdefault(r['task'],same)!=same:
            raise ValueError('different items in paired trial')
        if r['usd'] is None:
            if any(r[t] is not None for t in SCHEMA):
                raise ValueError('missing price')
        elif round(rate(r),7)!=r['usd']:
            raise ValueError('incorrect price')
        if not (r['grades'].count('E') <= r['citedHits'] <= r['readHits'] <= len(r['grades'])):
            raise ValueError('missing support')
        if r['mode'] in ('text','m21') and r['navigation']!=0:
            raise ValueError('unexpected navigation')
        if not (0<=r['reads']<=r['calls']<=(16 if r['mode']=='m21' else 32)):
            raise ValueError('calls')
    if sum(g[1] for g in grouped.values())!=(131 if public else 111):
        raise ValueError('denominator')
    if round(rate(recorded['review']),7) != recorded['review']['usd']:
        raise ValueError('review fee')
    if comparison(names,rows,recorded['review'])!=recorded:
        raise ValueError('summary changed')


def adjudicated(root):
    rows, old=load(root,'initial')
    verify(rows,True,old)
    by_key={(r['task'],r['mode']):r for r in rows}
    for record in json.loads((root/'adjudications.json').read_bytes()):
        row=by_key[(record['task'],record['mode'])]
        index=record['item']-1
        if (not record['basis'] or record['reviewHash']!=row['reviewHash']
            or record['recordHash']!=row['recordHash'] or not 0<=index<len(row['grades'])
            or row['grades'][index]!='S' or record['result']!='E'):
            raise ValueError('stale adjudication')
        row['grades']=row['grades'][:index]+'E'+row['grades'][index+1:]
    result=comparison({r['task'] for r in rows},rows,old['review'])
    verify(rows,True,result)
    return rows, result


def quality(public, holdout):
    # These numerical checks never confer approval, even if all pass.
    def assess(summary, mode):
        t = summary['totals'][mode]
        peer = summary['sides']['b'][mode]
        return dict(facts=t['E']/t['facts'] >= .97, full=t['full'] >= 76,
                    pairs=t['paired'] >= 36, peer=peer['E']/peer['facts'] >= .95,
                    time=t['mean'] <= 45, cost=t['meanUsd'] is not None and t['meanUsd'] <= .08)

    tests = {'public': assess(public, 'structure')}
    tests.update({'holdout-'+m: assess(holdout, m) for m in NEW})
    return dict(numerical=tests, allNumerical=all(all(g.values()) for g in tests.values()),
                criticalErrors='unverified', permissionViolations='unverified',
                independentApproval='absent', release='blocked')


def main():
    parser=argparse.ArgumentParser()
    parser.add_argument('folder',type=Path)
    folder=parser.parse_args().folder
    initial_review = adjudicated(folder)
    summaries = {}
    for k in ('public','holdout','workflow'):
        rows,result=load(folder,k)
        summaries[k] = result
        if k=='public' and (rows,result)!=initial_review:
            raise ValueError('adjudication mismatch')
        if k=='workflow':
            if summarize(rows)!=result:
                raise ValueError('workflow changed')
        else:
            verify(rows,k=='public',result)
        print(k,len(rows),'records verified')
    if quality(summaries['public'],summaries['holdout']) != json.loads((folder/'gate.json').read_bytes()):
        raise ValueError('release gate mismatch')
    manifest = json.loads((folder/'manifest.json').read_bytes())
    checksums = {p.name: hashlib.sha256(p.read_bytes()).hexdigest()
                 for p in folder.iterdir() if p.name!='manifest.json' and p.is_file()}
    if manifest['evidence'] != checksums:
        raise ValueError('evidence mismatch')
    print('verified gate and evidence hashes, release blocked')


if __name__=='__main__':
    main()
