"""Read-only independent checks of published scores and V1.0 calculator inputs.
Run from any directory with python3 -B. No answers, external calls or secrets.
"""
import csv
import hashlib
import json
from collections import Counter, defaultdict
from pathlib import Path
import random
import sys
from tempfile import TemporaryDirectory

HERE = Path(__file__).resolve().parent
DOCS = HERE.parents[2]
ROOT = DOCS.parent
sys.path.insert(0, str(DOCS/'metrics'))
import atlas_metrics as v1


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def read(path):
    return json.loads(path.read_bytes())


def table(path):
    with path.open(encoding='utf-8') as f:
        return list(csv.DictReader(f))


def metrology():
    observation = read(DOCS/'evaluation-research/quality/observation.json')
    drift = [k for k, v in observation['sha256'].items() if sha(ROOT/k) != v]
    observations = []
    for x in observation['trials']:
        observed = v1.evaluate(x['metric'], x['numerator'], x['denominator'], source=x['source'])
        observations.append(dict(**x, actual=observed))
    expected = ['unmeasured', 'unmeasured', 'unmeasured', 'reject',
                'unmeasured', 'inapplicable', 'unmeasured']
    # Substitute a legitimate but unrelated metric only in a private copy.
    plan = HERE.parent/'r1'
    with TemporaryDirectory() as tmp:
        folder = Path(tmp)
        (folder/'plan.json').write_bytes((plan/'plan.json').read_bytes())
        m = read(plan/'metrics.json')
        m['tasks']['E03']['primary'] = ['M05.3']
        (folder/'metrics.json').write_text(json.dumps(m))
        try:
            v1.check(folder)
        except ValueError:
            substitution = 'rejected'
        else:
            substitution = 'accepted'
    return dict(drift=drift, observations=observations,
                historicalMatches=sum(t['actual']==t['status'] for t in observations),
                violates=[x['metric'] for x,y in zip(observations,expected) if x['actual'] != y],
                unrelatedPrimary=substitution)


def cross(data):
    if len(data) != 40 or {x['task'] for x in data} != {f'P{i:02}' for i in range(1,41)}:
        raise ValueError('task set changed')
    return dict(sorted(Counter(x['peerCompleted']+x['candidate'] for x in data).items()))


def independent():
    changes = DOCS/'changes'
    old = read(changes/'CA-PRO-01/r1/runs/rc3/raw/public.json')['public']['scores']['total']
    m21 = table(changes/'CA-RAA-01/r1/runs/sol-01/raw/runs.csv')
    sdk = changes/'CA-SDK-01/r1/runs/rc1/raw'
    data = table(sdk/'public.csv')
    by_mode = {k:{x['task']:x for x in data if x['mode']==k}
               for k in ['m21','structure','text']}
    original = {x['task']:x for x in m21 if x['engine']=='sdk'}
    expected = {f'P{i:02}{side}' for i in range(1,41) for side in 'ab'}
    if any(set(d)!=expected for d in [original,*by_mode.values()]):
        raise ValueError('unmatched repository tasks')
    if any(by_mode['m21'][k]['recordHash']!=original[k]['recordHash'] for k in expected):
        raise ValueError('mismatched rescore')
    comparisons = {}
    for mode, rows in [('original',original), *by_mode.items()]:
        all_e = {k for k,x in rows.items() if set(x['grades'])=={'E'}}
        complete = [k for k in all_e if k.endswith('a') and k[:-1]+'b' in all_e]
        comparisons[mode] = dict(E=sum(x['grades'].count('E') for x in rows.values()),
            total=sum(len(x['grades']) for x in rows.values()), full=len(all_e), paired=len(complete))
    groups = defaultdict(lambda:[0,0])
    for key in sorted(expected):
        a,b = [by_mode[m][key] for m in ('structure','text')]
        if a['system']!=b['system'] or len(a['grades'])!=len(b['grades']):
            raise ValueError('not paired')
        groups[a['system']][0]+=a['grades'].count('E')-b['grades'].count('E')
        groups[a['system']][1]+=len(a['grades'])
    randomizer=random.Random(19)
    def rate(rows):
        delta, counts = zip(*rows)
        return 100*sum(delta)/sum(counts)
    bootstrap=sorted(rate(randomizer.choices(list(groups.values()), k=len(groups))) for _ in range(10000))
    rows=table(HERE.parent/'r1/runs/rc1/raw/pairs.csv')
    versions=[[x for x in rows if x['side']==k] for k in ['before','rc1']]
    matrix=[cross(v) for v in versions]
    before,after=[{r['task']:r for r in v} for v in versions]
    gain=sorted(k for k in before if before[k]['candidate']=='0' and after[k]['candidate']=='1')
    pattern=Counter(str(int(before[k]['missing']!='0'))+str(int(after[k]['missing']!='0')) for k in before)
    return dict(M18={k:old[k] for k in ('anchors','required','completed','launched')}, M21_M27=comparisons,
        M27_completion_candidate=cross(table(sdk/'workflow.csv')),
        differencePP=round(rate(groups.values()),3),
        cluster95PP=[round(bootstrap[i],2) for i in (249,9749)],
        M36_completion_candidate=matrix, M36_gain=gain, missingPattern=dict(pattern),
        gainsWithOldMissing=sum(before[k]['missing']!='0' for k in gain),
        gainsWithBlocks=sum(int(after[k]['blocked'])>0 for k in gain),
        candidatesWithBlocks=sum(r['candidate']=='1' and int(r['blocked'])>0 for r in versions[1]),
        candidatesWithoutPeer=sorted(k for k in after if after[k]['candidate']=='1' and after[k]['peerCompleted']=='0'),
        bothMissing=sorted(k for k in before if before[k]['missing']!='0' and after[k]['missing']!='0'))


if __name__ == '__main__':
    print(json.dumps(dict(history=independent(), contracts=metrology()), indent=2, sort_keys=True))
