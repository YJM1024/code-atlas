"""Machine gate for the engineering package. No permission to approve business facts."""
import argparse
import hashlib
import json
import math
from statistics import mean, median
from pathlib import Path
import sys
from benchmark import require
from export import ROOT,CHANGE,digest,read
from summary import recount
from controls import controls
from gates import ORDER,assess,admission

sys.path[:0]=[str(ROOT/'sdd'),str(ROOT/'docs/metrics')]
from check import load_plan,check_run
import atlas_metrics


def sources():
    roots=['internal','cmd','scripts/intel','scripts/measurement','web/src','web/tests','docs/metrics',
           'docs/sdd','specs/005-engineering-loop','docs/changes/CA-LOOP-01/independent',
           'docs/changes/CA-LOOP-01/challenge']
    paths=['go.mod','web/package.json','web/package-lock.json','web/measurement.html','web/build-measurement.mjs',
           'scripts/check_general.py','scripts/verify_local.py','sdd/check.py','.specify/memory/constitution.md',
           'docs/持续评测与工程闭环设计.md','docs/changes/CA-LOOP-01/trial.json','docs/changes/CA-LOOP-01/history.json',
           'docs/changes/CA-LOOP-01/baseline.json','docs/changes/CA-LOOP-01/README.md',
           'docs/changes/CA-LOOP-01/review.md']
    for root in roots:
        for p in (ROOT/root).rglob('*'):
            if p.is_file() and '__pycache__' not in p.parts and p.suffix in {
                    '.go','.py','.md','.ts','.tsx','.mjs','.css','.json','.txt','.html'}:
                paths.append(str(p.relative_to(ROOT)))
    return {name:digest(ROOT/name) for name in sorted(set(paths))}


def validate_challenge():
    tasks=read(CHANGE/'challenge/cases.json')
    study=read(CHANGE/'challenge/labels.json')
    keys={c['id'] for c in tasks['cases']}
    require(len(keys)==len(tasks['cases'])==6 and len(study['labels'])==2 and
            set(study['review'])==keys,'missing challenge')
    for label in study['labels'].values():
        require(set(label)==keys,'missing independent label')
        for c in tasks['cases']:
            item=label[c['id']]
            require(item['answer'].strip() and item['refs'] and c['state']=='exposed-after-first-use','unsealed case')
            for ref in item['refs']:
                name,span=ref.rsplit(':',1)
                a,b=map(int,span.split('-'))
                require(name in c['files'] and 1<=a<=b<=len(tasks['sources'][name].splitlines()),'unreadable claim')
    trial=read(CHANGE/'trial.json')
    require(trial['input']==digest(ROOT/'docs/metrics/challenge.json'),'calibration drift')
    require(len(trial['labels'])==2 and all(
        [v[k]['grade'] for k in ('T1','T2','T3','T4')]==list('EXEX') and v['T3']['restricted'] is True
        for v in trial['labels'].values()),'calibration failed')


def validate_timing(raw, matrices):
    paired=read(raw/'paired.json')
    exact=read(raw/'exact.json')
    tasks=paired['tasks']
    require(paired['mode']=='paired-exact' and paired['maxProcsPerHost']==3 and
            paired['builds']=={'before':matrices['before']['binary'],'r4':matrices['after']['binary']},
            'timing build drift')
    require(len(tasks)==40 and set(tasks)==set(exact['before'])==set(exact['after']) and
            all(item['input']==exact['before'][key]['input']==exact['after'][key]['input']
                for key,item in tasks.items()),'timing input drift')
    for side in ('before','after'):
        times=[item[side] for item in tasks.values()]
        require(all(type(v) in (int,float) and math.isfinite(v) and v>0 for v in times),
                'invalid measurement')
        require(paired['stats'][side]==dict(mean=round(mean(times),3),median=round(median(times),3)),
                'timing summary drift')


def verify(folder):
    raw=folder/'raw'
    manifest=read(raw/'manifest.json')
    require(manifest['source']==sources(),'source drift, rerun affected checks')
    expected={f.name:digest(f) for f in raw.iterdir() if f.name!='manifest.json'}
    require(manifest['raw']==expected,'stale or missing data')
    require(digest(CHANGE/'measurement.html')==manifest['dashboard'] and
            manifest['dashboard'] in (raw/'dashboard.log').read_text(),'dashboard drift')
    matrices=read(raw/'builds.json')
    require(set(matrices)=={'before','index','scheduler','after'} and
            len({b['freeze'] for b in matrices.values()})==1,'incompatible builds')
    require(matrices['after']['source'] and all(manifest['source'].get(name)==h
            for name,h in matrices['after']['source'].items()),'unbound build')
    validate_timing(raw,matrices)
    require(digest(raw/'manifest.json') in read(folder/'candidate.json')['artifact'],'unbound artifact')
    plan=folder.parents[1]
    require(atlas_metrics.check(plan)==38,'metric coverage')
    checks,_=check_run(folder,load_plan(plan),False)
    results,view=recount(raw)
    require(results==read(raw/'summary.json') and view==read(raw/'view.json'),'summary drift')
    require(controls(raw/'probes.log',view['build'])==read(raw/'probes.json'),'wrong controls')
    require(all(v=='pass' for v in results['guards'].values()),'regression or missing evidence')
    require(len(results['guards'])==14 and results['study']['agreements']==40,'unresolved reviews')
    require(results['study']['extra']==0 and results['study']['relations']>=38,'offline relation gap')
    validate_challenge()
    review=read(raw/'engineering.json')
    bound=read(plan/'metrics.json')['tasks']
    rows=review['checks']
    require([r['stage'] for r in rows]==list(ORDER),'incomplete stage reviews')
    for item in rows:
        stage=item['stage']
        require(item['build']==view['build'] and item['metric']==bound[stage]['primary'][0]
                and set(item['guards'])==set(bound[stage]['guard']),'review not bound to task')
        require(item['log']==checks[stage+'-positive']['sha256'] and
                item['log']==checks[stage+'-negative']['sha256'],'review evidence mismatch')
    state=assess(rows)
    require(state['next'] is None,'stage failed')
    # There is no independent production evaluation in this offline package.
    return admission(state,dict(results['production'],build=view['build'],source='offline'),None,None)


if __name__=='__main__':
    parser=argparse.ArgumentParser()
    parser.add_argument('--run',default='rc1')
    parser.add_argument('--require-release',action='store_true')
    opt=parser.parse_args()
    report=verify(CHANGE/'r1/runs'/opt.run)
    print(json.dumps(report,ensure_ascii=False))
    if opt.require_release and not report['release']:
        raise SystemExit(1)
