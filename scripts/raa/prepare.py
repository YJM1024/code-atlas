"""Freeze a public corpus. Do not pass the case file or this process to a worker."""
import argparse,hashlib,json,os,re,subprocess
from pathlib import Path
from urllib.parse import urlsplit

def digest(b):
    return hashlib.sha256(b).hexdigest()

def save(p,obj):
    data=(json.dumps(obj,sort_keys=True,ensure_ascii=False,indent=2)+'\n').encode()
    if p.exists():
        if p.read_bytes()!=data: raise ValueError('refusing to replace '+p.name)
    else: p.write_bytes(data)
    return digest(data)

def main():
    a=argparse.ArgumentParser()
    a.add_argument('fixtures',type=Path)
    a.add_argument('out',type=Path)
    x=a.parse_args()
    os.umask(0o077)
    x.out.mkdir(parents=True,exist_ok=True)
    mirrors=(x.fixtures/'pilots').resolve()
    index=json.loads((mirrors/'index.json').read_bytes())
    raw=(x.fixtures/'public-cases.json').read_bytes()
    if digest(raw)!='47ea0308959c3dee36f0858c430937a487f2113427ab490fefeaabd2a72e4281':
        raise ValueError('wrong public revision')
    tasks,oracle={},{}
    for c in json.loads(raw):
        repos=sorted({a['repo'] for a in c['expected']})
        assert len(repos)==2 and c['entry'] in repos
        for j,repo in enumerate([c['entry'],next(r for r in repos if r!=c['entry'])]):
            k=c['id']+('a','b')[j]
            r=next(r for r in index[c['system']] if r['id']==repo)
            url=urlsplit(r['url'])
            path=(mirrors/url.netloc/url.path.strip('/')).resolve()
            assert path.is_relative_to(mirrors) and re.fullmatch('[a-f0-9]{40}',r['commit'])
            task=dict(repo=repo,commit=r['commit'],question=c['question'],
                      hints=c['hints'] if not j else [],allow=['.'],deny=[],model='gpt-6.2-sol',effort='medium',
                      maxTools=16,maxBytes=48000,seconds=150)
            tasks[k]=dict(request=task,mirror=str(path.relative_to(mirrors)))
            oracle[k]=[a for a in c['expected'] if a['repo']==repo]
            for ref in oracle[k]:
                body=subprocess.check_output(['git','--git-dir='+str(path),'show',r['commit']+':'+ref['file']])
                assert 1<=ref['line']<=ref['end']<=len(body.splitlines())
    assert len(tasks)==80 and sum(map(len,oracle.values()))==131
    freeze={'schema':1,'dataset':digest(raw),'tasks':save(x.out/'tasks.json',tasks),
            'oracle':save(x.out/'oracle.json',oracle),'tasks_n':80,'facts_n':131}
    save(x.out/'corpus.json',freeze)
    print(freeze)

if __name__=='__main__':main()
