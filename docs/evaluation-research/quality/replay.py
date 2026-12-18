"""Read local, redacted exports only. Do not import the product or an evaluator."""
from collections import Counter, defaultdict
from decimal import Decimal as D
from hashlib import sha256
from pathlib import Path
import csv, json, math, random, statistics, sys

ROOT = Path(__file__).resolve().parents[1]
CH = ROOT.parent / 'changes'
SDK = CH/'CA-SDK-01/r1/runs/rc1/raw'
RAA = CH/'CA-RAA-01/r1/runs/sol-01/raw'
PRO = CH/'CA-PRO-01/r1/runs/rc3'
files = {}

def raw(path):
    blob = path.read_bytes()
    files[str(path.relative_to(ROOT.parent.parent))] = sha256(blob).hexdigest()
    return blob.decode('utf-8')

def rows(path):
    return list(csv.DictReader(raw(path).splitlines()))

def require(test, msg):
    if not test:
        raise ValueError(msg)

def table(data, n, folder):
    require(len(data) == n and len({x['task'] for x in data}) == n, folder + ' keys')
    require(all(set(x['grades']) <= set('ESPXU') and x['grades'] for x in data), folder + ' grades')
    require(all(x['usd'] and x['seconds'] for x in data), folder + ' usage')
    for x in data:
        i, c, w, o, r = [int(x[k]) for k in ('input','cached','write','output','reasoning')]
        require(i >= c+w and o >= r and min(i,c,w,o,r)>=0,folder+' subset')
        require(D(x['usd']) == (2*(i-c-w)+D('.1')*c+D('2.5')*w+10*o)/10**6,folder+' price')
    by = {x['task']: x for x in data}
    yes = {t for t,x in by.items() if set(x['grades'])=={'E'}}
    clean = {t for t in yes if int(by[t]['extra'])==0}
    pairs = lambda a: sum(t.endswith('a') and t[:-1]+'b' in a for t in a)
    sec = sorted(D(x['seconds']) for x in data)
    return dict(tasks=n, facts=sum(len(x['grades']) for x in data),
                E=sum(x['grades'].count('E') for x in data),full=len(yes),paired=pairs(yes),
                clean=len(clean),cleanPaired=pairs(clean),readHits=sum(int(x['readHits']) for x in data),
                extra=sum(int(x['extra']) for x in data),meanSec=float(sum(sec)/n),p95=float(sec[math.ceil(.95*n)-1]),
                meanUSD=float(sum(D(x['usd']) for x in data)/n))

def wilson(x,n,z=1.959963984540054):
    p=x/n
    a=p+z*z/(2*n)
    b=z*math.sqrt(p*(1-p)/n+z*z/(4*n*n))
    return [round(100*(a+k*b)/(1+z*z/n),2) for k in (-1,1)]

def paired(a,b):
    x, y = [{r['task']:r for r in group} for group in (a,b)]
    require(x.keys()==y.keys(), 'paired keys')
    systems=defaultdict(lambda:[0,0])
    qs=Counter()
    for t in sorted(x):
        ra,rb=x[t],y[t]
        require(ra['system']==rb['system'] and len(ra['grades'])==len(rb['grades']),'pair definition')
        diff=ra['grades'].count('E')-rb['grades'].count('E')
        qs[t[:-1]]+=diff
        pair=systems[ra['system']]
        pair[0]+=diff
        pair[1]+=len(ra['grades'])
    v=list(systems.values())
    def pct(pairs):
        return 100*sum(i for i,j in pairs)/sum(j for i,j in pairs)
    rng=random.Random(19)
    arr=sorted(pct(rng.choices(v,k=len(v))) for _ in range(10000))
    loo=[pct(v[:i]+v[i+1:]) for i in range(len(v))]
    return dict(systems=len(v),wins=sum(i>0 for i in qs.values()),draws=sum(i==0 for i in qs.values()),
                losses=sum(i<0 for i in qs.values()),delta=sum(qs.values()),
                cluster95pp=[round(arr[i],2) for i in (249,9749)],microPP=round(pct(v),3),
                macroPP=round(statistics.mean(pct([s]) for s in v),3),
                leaveOneSystemOutPP=[round(min(loo),3),round(max(loo),3)])

def intel():
    base=CH/'CA-INTEL-01/r1/runs/rc1/raw'
    f=json.loads(raw(base/'freeze.json'))
    ref=json.loads(raw(base/'summary.json'))
    require(all(f['before'][k]==f['rc1'][k] for k in ('driver','tasks')), 'replay environment')
    data=rows(base/'pairs.csv')
    both=[{x['task']:x for x in data if x['side']==name} for name in ('before','rc1')]
    old,new=both
    require(len(data)==80 and len(old)==40 and old.keys()==new.keys(), 'M36 sample')
    counts={}
    for name,z in zip(('before','rc1'),both):
        d={k:sum(int(x[k]) for x in z.values()) for k in ('jobs','additional','candidate','peerScheduled','peerCompleted','missing','hit','needed','protocol','blocked')}
        d['full']=sum(x['hit']==x['needed'] for x in z.values())
        d['flagged']=sum(int(x['blocked'])>0 for x in z.values())
        require(all(ref[name][k]==v for k,v in d.items()),'M36 export totals')
        d['withPeer']=sum(x['candidate']==x['peerCompleted']=='1' for x in z.values())
        counts[name]=d
    strata=defaultdict(Counter)
    wins=[]
    for k in old:
        a,b=old[k],new[k]
        require((a['system'],a['needed'])==(b['system'],b['needed']),'M36 membership')
        key=''.join(str(int(int(r['missing'])>0)) for r in (a,b))
        strata[key].update(n=1,before=int(a['candidate']),after=int(b['candidate']))
        if a['candidate'] < b['candidate']: wins.append(k)
    require(sorted(wins)==sorted(ref['candidate']['gain']) and not ref['candidate']['loss'],'M36 gain')
    counts['missingStrata']=dict(strata)
    counts['changedSystems']=sorted(Counter(new[k]['system'] for k in wins).values())
    counts['gainsWithFlags']=sum(int(new[k]['blocked'])>0 for k in wins)
    counts['flaggedCandidates']=sum(int(x['blocked'])>0 and x['candidate']=='1' for x in new.values())
    require(counts['changedSystems']==[2,5] and counts['gainsWithFlags']==7 and strata['10']['n']==6,'stratum shift')
    require(ref['replayGate']['metrics']['N0']=='unmeasured' and not ref['replayGate']['eligible'], 'M36 boundary')
    return counts

def compute():
    old=json.loads(raw(PRO/'raw/public.json'))['public']['scores']['total']
    pro={k:old[k] for k in ('launched','completed','anchors','required')}
    require(list(pro.values())==[120,120,282,393],'M18 values')
    a=[x for x in rows(RAA/'runs.csv') if x['engine']=='sdk']
    data=rows(SDK/'public.csv')
    initial=rows(SDK/'initial.csv')
    review=raw(SDK/'holdout-review.md')
    initial_by={(x['task'],x['mode']):x for x in initial}
    for f in ('initial.csv','initial.json','holdout.csv','holdout.json'):
        raw(SDK/f)
        require(files[str((SDK/f).relative_to(ROOT.parent.parent))] in review,'review hash '+f)
    adjusted=Counter()
    require(len(initial_by)==len(initial)==len(data), 'all pre-reviews')
    for x in data:
        before=initial_by[x['task'],x['mode']]
        require(before['recordHash']==x['recordHash'] and len(before['grades'])==len(x['grades']),'review identity')
        for u,v in zip(before['grades'],x['grades']):
            if u!=v:
                require(u=='S' and v=='E','unexpected adjustment')
                adjusted[x['mode']]+=1
    require(adjusted=={'text':2,'structure':1,'m21':1},'four citation adjustments')
    ref=json.loads(raw(SDK/'public.json'))
    modes={m:[r for r in data if r['mode']==m] for m in ('m21','text','structure')}
    require(len(data)==240,'public count')
    original={r['task']:r['recordHash'] for r in a}
    require(original=={r['task']:r['recordHash'] for r in modes['m21']}, 'run identity')
    summary={m:table(group,80,m) for m,group in dict(original=a,**modes).items()}
    for m in modes:
        require(all(summary[m][k]==ref['totals'][m][k] for k in ('E','full','paired','facts','readHits')),m+' aggregate')
    require([s['E'] for s in summary.values()]==[121,120,121,124],'published E')
    nav=modes['structure']
    require([sum(int(r['navigation'])>0 for r in nav),sum(int(r['calls'])==32 for r in nav),
             sum(int(r['navigation'])>0 and int(r['calls'])==32 for r in nav)]==[69,22,17],'navigation intersection')
    prior={r['task'] for r in a if set(r['grades'])=={'E'}}
    current={r['task'] for r in nav if set(r['grades'])=={'E'}}
    require((len(prior-current),len(current-prior))==(3,5),'M21 to M27 transitions')
    diff=paired(modes['structure'],modes['text'])
    require(all(diff[k]==v for k,v in ref['paired']['structure-text'].items()),'cluster interval')
    hold=rows(SDK/'holdout.csv')
    hm={m:[r for r in hold if r['mode']==m] for m in ('structure','repeat2','repeat3')}
    runs=[table(v,80,k) for k,v in hm.items()]
    stable=defaultdict(list)
    for r in hold:
        stable[r['task']].append(r['grades'])
    require(len(hold)==240 and len(stable)==80 and all(len(g)==3 and len(set(map(len,g)))==1 for g in stable.values()),'repeat groups')
    full={k for k,g in stable.items() if set(''.join(g))=={'E'}}
    repeat=dict(E=sum(x['E'] for x in runs),facts=sum(x['facts'] for x in runs),pairs=sum(x['paired'] for x in runs),
                sameGrade=sum(len(set(c))==1 for g in stable.values() for c in zip(*g)),
                alwaysFull=len(full),alwaysPairs=sum(k.endswith('a') and k[:-1]+'b' in full for k in full),
                systems=len({r['system'] for r in hold}))
    require(list(repeat.values())[:6]==[327,333,114,107,76,36],'repeat values')
    wf=rows(SDK/'workflow.csv')
    require({r['task'] for r in wf}=={f'P{i:02d}' for i in range(1,41)} and len(wf)==40,'workflow keys')
    flow={k:sum(int(x[k]) for x in wf) for k in ('jobs','additional','peerScheduled','peerCompleted','candidate','hit','needed','protocol','weak','unknownCost')}
    flow['fullHits']=sum(r['hit']==r['needed'] for r in wf)
    oracle=json.loads(raw(SDK/'workflow.json'))
    require(all(oracle[k]==v for k,v in flow.items()),'workflow totals')
    require(flow['unknownCost']==0,'missing cost')
    flow['peerCandidate']=dict(Counter(x['peerCompleted']+x['candidate'] for x in wf))
    flow['jointProtocol']=sum(x['protocol']=='1' and x['peerCompleted']=='1' and x['candidate']=='1' for x in wf)
    flow['knownUSD']=float(sum(D(x['measuredUSD']) for x in wf))
    flow['failedUSD']=float(sum(D(x['measuredUSD']) for x in wf if x['candidate']=='0'))
    flow['candidateUSD']=round(flow['knownUSD']/flow['candidate'],7)
    flow['perQuestionUSD']=round(flow['knownUSD']/len(wf),7)
    flow['launchWilsonPctIllustrative']=wilson(flow['peerScheduled'],len(wf))
    require(flow['peerCandidate']=={'10':5,'11':31,'01':1,'00':3} and flow['jointProtocol']==6,'workflow cross checks')
    require(abs(flow['knownUSD']-oracle['knownUSD'])<1e-7,'usage')
    examples=dict(zeroFailuresUpperPct=round(100*(1-.05**(1/40)),3),
                  trialsForOnePct=math.ceil(math.log(.05)/math.log(.99)),conditionalP95=sorted([1]*18+[1.1,4])[18],
                  f1=round(2*3/(6+4),2),indexParity=30/(.08-.05),qualityParity=round(30/(.08*.7/.8-.05)),
                  scenarioBudget=10000*(1-D('.995')),linkedPairBound=[max(0,36+32-40),min(36,32)])
    return dict(m36= intel(),m18=pro,adjusted=dict(adjusted),public=summary,paired=diff,holdout=repeat,workflow=flow,examples=examples,inputs=files)

if __name__=='__main__':
    blob=json.dumps(compute(),ensure_ascii=False,indent=2,sort_keys=True,default=str)+'\n'
    dest=ROOT/'quality/replay.json'
    if '--check' in sys.argv:
        require(blob==dest.read_text(),'freeze mismatch')
        print('replay matches')
    else:
        dest.write_text(blob)
        print(blob)
