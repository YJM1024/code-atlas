"""Versioned case, agreement and paired comparison contracts. Standard library only."""
from collections import Counter, defaultdict
import random


def require(condition, error):
    if not condition:
        raise ValueError(error)


def cohort(cases):
    families, index = {}, {}
    for case in cases:
        key, family, split = (case[k] for k in ('id','family','split'))
        require(key and family and case['revision'] and key not in index, 'unknown or repeated case')
        require(split in ('development','regression','holdout'), 'unknown split')
        require(families.setdefault(family, split)==split, 'family leakage')
        require(not (case.get('exposed') and split=='holdout'), 'holdout previously exposed')
        require(type(case['required']) is int and case['required']>0, 'empty truth')
        index[key]=case
    require(index, 'missing manifest')
    return index


def adjudicate(votes, required, author):
    """Do not combine votes into a positive decision without two independent assessments."""
    require(isinstance(author,str) and author.strip(),'missing author')
    people={author}
    result=dict(decision='pending',grades='U'*required,extra=[],relation='unknown',agreement=False)
    require(len(votes)<=3, 'unexpected votes')
    for i,v in enumerate(votes):
        require(v['reviewer'].strip() and v['reviewer'].strip()==v['reviewer'] and v['reviewer'] not in people and v['reason'].strip(), 'non-independent grade')
        people.add(v['reviewer'])
        require((i==2)==(v.get('role')=='arbiter'), 'invalid arbitration')
        require(len(v['grades'])==required and set(v['grades'])<=set('ESPXU'), 'invalid grades')
        require(v['relation'] in ('proved','partial','unknown','na') and isinstance(v['extra'],list),'invalid vote')
    if len(votes)<2:
        return result
    left,right=votes[:2]
    agree=all(left[k]==right[k] for k in ('grades','extra','relation'))
    if not agree and len(votes)<3:
        return result
    require(not (agree and len(votes)==3), 'unexpected override')
    chosen=votes[-1]
    passed=set(chosen['grades'])=={'E'} and not chosen['extra'] and chosen['relation'] in ('proved','na')
    return dict(decision='pass' if passed else 'fail',agreement=agree,
                **{k:chosen[k] for k in ('grades','extra','relation')})


def evaluate(cases, attempts, judgments):
    """One preregistered attempt per case. Retests use a separate run."""
    index=cohort(cases)
    results,seen={},set()
    for a in attempts:
        key=a['id']
        require(key in index and key not in seen and a['attempt']==1,'wrong attempt')
        require(index[key]['revision']==a['revision'],'stale question')
        require(a['state'] in ('ok','timeout','failed','restricted','judge_error'),'invalid terminal state')
        seen.add(key)
        if a['state'] in ('ok','restricted'):
            require(isinstance(a['evidence'],list) and a['evidence'] and all(
                    isinstance(v,str) and v.strip() for v in a['evidence']),'missing receipt')
            for vote in judgments.get(key,[]):
                require(vote.get('revision')==a['revision'] and vote.get('evidence')==a['evidence']
                        and vote.get('attempt')==a['attempt'] and vote.get('build')==a.get('build')
                        and (not index[key].get('relationRequired',True) or vote['relation']!='na'),'stale grade')
            verdict=adjudicate(judgments.get(key,[]),index[key]['required'],a['author'])
        else:
            require(not judgments.get(key),'vote without output')
            verdict=dict(decision='pending' if a['state']=='judge_error' else 'fail')
        results[key]=dict(state=a['state'],**verdict)
    require(set(judgments)<=seen,'orphan grade')
    for key in index:
        results.setdefault(key,dict(state='missing',decision='pending'))
    return results


def totals(results):
    counts=Counter(v['decision'] for v in results.values())
    n=len(results)
    known=counts['pass']+counts['fail']
    return dict(coverage=[known,n],n0=[counts['pass'],n] if known==n and n else None,
                bounds=[counts['pass'],n-counts['fail'],n] if known else None,
                pending=n-known)


def pair(before, after, field):
    """Question pairs are inseparable. Sample whole families with replacement."""
    require(before and before.keys()==after.keys(),'unmatched pair')
    gained,lost,groups=[],[],defaultdict(lambda:[0,0,0])
    for k,a in sorted(before.items()):
        b=after[k]
        require(a['input'] and a['input']==b['input'] and a['family']==b['family'],'pair drift')
        x,y=a[field],b[field]
        require(type(x) is bool and type(y) is bool,'unobserved pair')
        g=groups[a['family']]
        g[0]+=x
        g[1]+=y
        g[2]+=1
        if y!=x:
            (gained if y else lost).append(k)
    data=list(groups.values())
    def delta(rows):
        return round(100*sum(b-a for a,b,n in rows)/sum(n for a,b,n in rows),3)
    rng=random.Random(19)
    draws=sorted(delta(rng.choices(data,k=len(data))) for _ in range(10000)) if len(data)>1 else []
    return dict(gained=gained,lost=lost,priorWins=sum(row[0] for row in data),
                currentWins=sum(row[1] for row in data),n=len(after),systems=dict(groups),deltaPP=delta(data),
                cluster95PP=[draws[249],draws[9749]] if draws else None)
