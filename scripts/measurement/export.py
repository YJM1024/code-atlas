"""Private freeze -> anonymous, versioned case and execution evidence.

The assessor reads the oracle only after the independent round is sealed.
The replay binary receives neither answers nor the necessary-peer labels.
"""
import argparse
import hashlib
import math
import json
from pathlib import Path
from collections import Counter
from benchmark import require, evaluate, cohort
from ledger import Ledger, record

ROOT=Path(__file__).resolve().parents[2]
CHANGE=ROOT/'docs/changes/CA-LOOP-01'


def read(path):
    return json.loads(path.read_bytes())


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def opaque(value):
    return hashlib.sha256(value.encode()).hexdigest()[:16]


def write(path,value):
    path.write_text(json.dumps(value,indent=2,ensure_ascii=False,allow_nan=False)+'\n')


def grade(folder):
    frozen=read(folder/'freeze.json')
    require(set(frozen['tasks'])=={str(i) for i in range(1,41)},'incomplete freeze')
    locks=read(CHANGE/'baseline.json')['inputs']
    for key in ('questions.json','repos.json','read.py','capture.py','judge.py'):
        require(digest(folder/key)==locks[str((folder/key).relative_to(ROOT))],'changed input')
    gold=folder.parent/'sdk-rc1/public-inputs/oracle.json'
    require(digest(gold)==locks[str(gold.relative_to(ROOT))],'changed truth')
    oracle=read(gold)
    questions=read(folder/'questions.json')
    systems=sorted({x['repos'][0].split('/')[0] for x in questions.values()})
    require(len(systems)==8,'family drift')
    cases,attempts,marks,public,peers=[],[],{},{},{}
    for key,t in frozen['tasks'].items():
        n=int(key)
        task=f'P{n:02}'
        g=(n-1)//10
        reader='ABCD'[g]
        a,b='CDAB'[g],'BADC'[g]
        needed=len(oracle[task+'a'])+len(oracle[task+'b'])
        peer=oracle[task+'b'][0]['repo']
        entry=questions[key]['repos'][0]
        require(entry==oracle[task+'a'][0]['repo'] and entry!=peer,'wrong entry')
        family='S%02d'%(systems.index(entry.split('/')[0])+1)
        peers[task]=(entry,peer)
        require(t['first'] and 0<t['calls']<=32 and 0<t['size']<=80000 and
                t['reads'] and t['claims'] and t['refs'],'invalid investigation')
        require(digest(folder/reader/(key+'.json'))==t['answer'] and
                digest(folder/'logs'/(key+'.jsonl'))==t['log'],'answer drift')
        cases.append(dict(id=task,family=family,split='regression',revision=frozen['input'],required=needed))
        attempts.append(dict(id=task,revision=frozen['input'],attempt=1,state='ok',author=reader,evidence=[t['log']]))
        votes=[]
        for person,name in [(a,'review'),(b,'second')]:
            path=folder/person/(name+'.json')
            v=read(path)[key]
            require(len(v['basis'])==needed and all(s.strip() for s in v['basis']) and
                    v['relation']['reason'].strip(),'missing independent basis')
            votes.append(dict(revision=frozen['input'],attempt=1,evidence=[t['log']],grades=v['grades'],relation=v['relation']['state'],extra=v['extra'],
                              reviewer=person,reason=digest(path)))
        marks[task]=votes
        public[task]=dict(family=family,reader=reader,required=needed,
                          reviews=[dict(actor=v['reviewer'],grades=v['grades'],relation=v['relation'],
                                        extra=len(v['extra']),hash=v['reason']) for v in votes],
                          **{k:t[k] for k in ('calls','size','reads','claims','refs','answer','log')})
    require(sum(c['required'] for c in cases)==131,'changed denominator')
    results=evaluate(cases,attempts,marks)
    for k,r in results.items():
        public[k].update(grades=r['grades'],extra=len(r['extra']),relation=r['relation'],
                         decision=r['decision'],agreement=r['agreement'])
    return public,peers


def host(folder,version,window,public,peers,db=None,*,legacy=False):
    root=folder/'runs'/version
    meta=read(root/'meta.json')
    require(meta==dict(binary=digest(folder/version),freeze=digest(folder/'freeze.json')),'run seal')
    repos=read(folder/'repos.json')
    q=read(folder/'questions.json')
    rows={}
    for task,study in public.items():
        n=int(task[1:])
        path=root/f'{window}-{n}.json'
        raw=read(path)
        require(raw['n']==n and raw['input']==read(folder/'runs/before'/path.name)['input'],'mismatched pair')
        r=raw['result']
        w=r['workflow']
        entry,peer=peers[task]
        jobs=w.get('taskReports') or []
        require(jobs and jobs[0]['repo']==entry,'entry absent')
        active=[j for j in jobs if j['stage'] not in ('blocked','queued')]
        require(len(active)<=3 and len(set(j['id'] for j in jobs))==len(jobs),'job budget or identity')
        allowed=q[str(n)]['repos']
        require(math.isfinite(r['seconds']) and r['seconds']>=0,'invalid clock')
        for j in jobs:
            require(j['stage'] in {'done','failed','blocked'},'non-terminal task')
            require(all(type(j[f]) is int and j[f]>=0 for f in ('calls','bytes')),'negative observations')
            require(0<j['budgetUSD']<=.2 and (j.get('cost') is None and j['stage']!='done' or
                    type(j.get('cost')) in (int,float) and 0<=j['cost']<=j['budgetUSD']),'invalid usage')
            require(j['repo'] in allowed and repos[j['repo']]['commit']==j['commit'],'repo drift')
            require(j['calls']<=32 and j['bytes']<=80000 and j['budgetUSD']<=.2,'job limit')
        require(sum(j['cost'] if j.get('cost') is not None else j['budgetUSD']
                    for j in active)<=.4,'cost limit')
        access=r.get('access',[])
        verified=[a for a in access if a['state']=='verified']
        if db is not None or access or not legacy:
            require(len(access)==3*len(allowed) and
                    all([a['state'] for a in access if a['repo']==k]==['requested','resolved','verified']
                        for k in allowed),'access lifecycle')
            require(sorted(a['repo'] for a in verified)==sorted(allowed) and
                    sorted(a['repo'] for a in access if a['state']=='requested')==sorted(allowed)
                    and all(a['locked']==a['actual']==repos[a['repo']]['commit'] for a in verified),
                    'acquisition trace incomplete')
        started=any(j['repo']==peer for j in active)
        completed=any(j['repo']==peer and j['stage']=='done' for j in active)
        candidate=bool(r['status']=='ok' and w.get('evidence') and w.get('summaryEvidence'))
        checks=w.get('insight',{}).get('checks') or []
        trace=digest(path)
        key=window+'-'+task
        rows[task]=dict(family=study['family'],input=raw['input'],started=started,completed=completed,
            candidate=candidate,joint=candidate and completed,blocked=sum(c['state']=='blocked' for c in checks),
            jobs=len(active),done=sum(j['stage']=='done' for j in jobs),extra=sum(j['repo'] not in (entry,peer) for j in active),
            missing=r['missing'],status=r['status'],trace=trace,checkouts=len(verified) if access else None,
            seconds=r['seconds'],build=meta['binary'][:12])
        if db is not None:
            def add(ident,kind,**fields):
                db.append(record(key,ident,kind,**fields),lambda k:k==key)
            add('run','run',build=meta['binary'],question=task,scene='offline-v1',revision=raw['input'],
                attempt='1',state=r['status'],digest=trace)
            for i,j in enumerate(jobs):
                ident=f'j{i}'
                add(ident,'job',parent='run',repo=opaque(j['repo']),revision=j['commit'],state=j['stage'])
                if j['stage']!='done':
                    continue
                # Replay findings contain neutral positions, never a business verdict.
                add(ident+'e','evidence',parent=ident,digest=study['log'],source=study['answer'])
                add(ident+'c','claim',parent=ident+'e',state='neutral',entity='v1')
                add(ident+'v','verify',parent=ident+'c',state='receipt',digest=trace)
                add(ident+'d','decision',parent=ident+'v',state='unmeasured',revision='v2')
                require(len(db.trace(key,ident+'d',lambda k:k==key))==6,'broken trace')
    return rows


if __name__=='__main__':
    p=argparse.ArgumentParser()
    p.add_argument('folder',type=Path)
    p.add_argument('candidate')
    p.add_argument('scheduler')
    p.add_argument('out',type=Path)
    p.add_argument('--index',default='index')
    args=p.parse_args()
    path=args.folder.resolve()
    out=args.out
    out.mkdir(parents=True,exist_ok=True)
    public,peers=grade(path)
    write(out/'cases.json',public)
    db=Ledger(path/('events-'+args.candidate+'.sqlite'))
    try:
        modes={'before':'before','index':args.index,'scheduler':args.scheduler,'after':args.candidate}
        for window in ('exact','wide'):
            series={label:host(path,name,window,public,peers,db if label=='after' else None,
                               legacy=label in ('before','scheduler'))
                    for label,name in modes.items()}
            write(out/(window+'.json'),series)
        write(out/'events.json',dict(rows=db.audit(),head=db.head(),runs=80,build=digest(path/args.candidate)[:12]))
    finally:
        db.close()
