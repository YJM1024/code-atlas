"""Local, public-only retrieval probe. Does not run any sample repository."""
import argparse, hashlib, json, math, re, sqlite3, statistics, subprocess, time
from pathlib import Path
from tempfile import TemporaryDirectory
from collections import Counter
from collections import defaultdict
from itertools import islice

WIDTH = 12
KS = (1, 5, 20)
TOKEN = re.compile(rb'[a-zA-Z_][a-zA-Z0-9_]{2,}')
CASES = '47ea0308959c3dee36f0858c430937a487f2113427ab490fefeaabd2a72e4281'
INDEX = '56ee21db8bad632fd17b23f6ad5d65b633cd1d4b0ab84935e3130c4f4d631aeb'

def read(p,sha):
    b=p.read_bytes()
    if hashlib.sha256(b).hexdigest()!=sha: raise ValueError('unexpected corpus')
    return json.loads(b)

def gitfiles(repo):
    cmd=['git','--git-dir='+repo['dir']]
    files=subprocess.check_output(cmd+['ls-tree','-rz',repo['commit']]).split(b'\0')
    # No checkout, filters, sample programs, submodules, or symlinks.
    with subprocess.Popen(cmd+['cat-file','--batch'],stdin=subprocess.PIPE,stdout=subprocess.PIPE) as p:
        for f in files:
            if not f: continue
            meta,path=f.split(b'\t',1)
            mode,kind,oid=meta.split()
            if not mode.startswith(b'100') or kind!=b'blob':continue
            p.stdin.write(oid+b'\n');p.stdin.flush()
            head=p.stdout.readline().split()
            assert head[:2]==[oid,b'blob']
            data=p.stdout.read(int(head[2]))
            assert p.stdout.read(1)==b'\n'
            yield path.decode(),data
        p.stdin.close()
        assert p.wait()==0

def build(repo,base):
    keys=[]; docs=[]; stats=Counter()
    for path,data in gitfiles(repo):
        stats['regular']+=1
        if len(data)>2097152 or b'\0' in data:
            stats['skipped']+=1
            continue
        lines=data.split(b'\n')
        for i in range(0,len(lines),WIDTH):
            tokens=TOKEN.findall(b'\n'.join(lines[i:i+WIDTH]).lower())
            if not tokens: continue
            keys.append((path,i+1))
            docs.append(b' '.join(tokens).decode('ascii'))
    base.write_text('\n'.join(docs)+'\n')
    db=sqlite3.connect(':memory:')
    db.execute("""CREATE VIRTUAL TABLE w USING fts5(body, tokenize="unicode61 tokenchars '_'")""")
    db.executemany('INSERT INTO w VALUES(?)',((t,) for t in docs))
    stats['windows']=len(keys)
    return keys,docs,db,stats

def lookup(pool,tokens,method):
    if not tokens:return []
    f,keys,docs,db=pool
    if method=='rg':
        p=subprocess.run(['rg','--no-config','--no-heading','--color','never','-n','-w',
                          '-e','|'.join(sorted(tokens)),str(f)],stdout=subprocess.PIPE,check=False)
        if p.returncode not in (0,1):raise ValueError(p.returncode)
        ids=[int(l.split(b':',1)[0])-1 for l in p.stdout.splitlines()]
        ids.sort(key=lambda j:-len(tokens.intersection(docs[j].split())))
        return ids[:max(KS)]
    term=' OR '.join('"'+t+'"' for t in sorted(tokens))
    return [v[0]-1 for v in db.execute('SELECT rowid FROM w WHERE w MATCH ? ORDER BY bm25(w),rowid LIMIT 20',(term,))]

def investigate(pools,question,hints):
    q={t.decode() for t in TOKEN.findall(question.lower().encode())}
    h={t.decode() for t in TOKEN.findall(' '.join(hints).lower().encode())}
    results={}
    for method,terms in [('q',q),('rg',q|h),('fts',q|h),('expand',q|h)]:
        t=time.perf_counter()
        found={r:lookup(p,terms,method) for r,p in pools.items()}
        if method=='expand' and terms:
            # Candidate terms from first two hits per repo. Rank by cross-repo
            # document frequency, then by length and spelling. Reserve half for initial search.
            counts=Counter()
            for r,hits in found.items():
                for j in hits[:2]:
                    counts.update({s for s in pools[r][2][j].split() if len(s)>=6 and s not in terms})
            common={}
            for w in sorted(counts,key=lambda s:(-counts[s],-len(s),s))[:40]:
                df=[p[3].execute('select count(*) from w where w match ?',('"'+w+'"',)).fetchone()[0] for p in pools.values()]
                if sum(n>0 for n in df)>=2:common[w]=sum(df)
            more=set(sorted(common,key=lambda s:(common[s],-len(s),s))[:6])
            for r,p in pools.items():
                extra=lookup(p,more,method)
                candidates=[]
                for j in range(max(KS)):
                    for seq in (found[r],extra):
                        if len(seq)>j and seq[j] not in candidates:candidates.append(seq[j])
                found[r]=candidates[:max(KS)]
        hit={r:[pools[r][1][j] for j in v] for r,v in found.items()}
        results[method]=(hit,round(1000*(time.perf_counter()-t),3))
    return results,bool(q)

def evaluate(cases,idx,base):
    results=[]; totals=Counter()
    for system,repos in idx.items():
        start=time.perf_counter()
        pools={}
        for i,repo in enumerate(repos):
            f=base/str(i)
            *data,stats=build(repo,f)
            pools[repo['id']]=(f,*data);totals.update(stats)
        totals['build_s']+=time.perf_counter()-start
        for case in cases:
            if case['system']!=system:continue
            runs,lex=investigate(pools,case['question'],case['hints'])
            # Scorer alone reads the reference intervals.
            refs=case['expected']
            for method,(hits,ms) in runs.items():
                def rank(ref):
                    for j,(path,n) in enumerate(hits[ref['repo']],1):
                        if path==ref['file'] and n<=ref['end'] and n+WIDTH>ref['line']:return j
                    return 0
                ranks=[rank(r) for r in refs]
                results.append(dict(system=system,case=case['id'],mode=method,ms=ms,
                    query_has_terms=lex,n=len(refs),hits=[sum(0<k<=m for k in ranks) for m in KS],
                    entry5=sum(0<k<=5 for k,r in zip(ranks,refs) if r['repo']==case['entry']),
                    entry_n=sum(r['repo']==case['entry'] for r in refs),shown5=sum(min(len(v),5) for v in hits.values())))
        for p in pools.values():p[3].close()
        print(system, len(results), flush=True)
    return totals,results

def main():
    ap=argparse.ArgumentParser()
    ap.add_argument('public_root',type=Path)
    ap.add_argument('out',type=Path)
    a=ap.parse_args()
    cases=read(a.public_root/'public-cases.json',CASES)
    idx=read(a.public_root/'pilots/index.json',INDEX)
    with TemporaryDirectory() as base:counts,rows=evaluate(cases,idx,Path(base))
    assert len(rows)==160
    data={'sqlite':sqlite3.sqlite_version,'rg':subprocess.check_output(['rg','--version'],text=True).splitlines()[0],
          'counts':counts,'k':KS,'lines':WIDTH,'cases_sha256':CASES,'index_sha256':INDEX,'rows':rows}
    a.out.write_text(json.dumps(data,ensure_ascii=False,indent=2)+'\n')
    print(counts)
    for m in ['q','rg','fts','expand']:
        r=[x for x in rows if x['mode']==m]
        times=sorted(x['ms'] for x in r)
        print(m,[sum(x['hits'][i] for x in r) for i in range(3)],sum(x['entry5'] for x in r),
              sum(x['hits'][1]==x['n'] for x in r),round(statistics.mean(times),2),times[37])
if __name__=='__main__':main()
