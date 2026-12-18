"""Verify an independent investigation and replay neutral observations on a local build."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
from functools import lru_cache

from benchmark import require
from export import digest, read

REDACT = re.compile(r"""sk-[A-Za-z0-9_-]{20,}|-----BEGIN [A-Z ]*PRIVATE KEY|(?:password|api_key|secret_key)\s*[:=]\s*["'][^"']{6,}["']""",re.I)


def hashed(data):
    return hashlib.sha256(data).hexdigest()


def emit(path,data):
    with path.open('x') as f:
        json.dump(data,f,ensure_ascii=False,allow_nan=False)


class Playback:
    def __init__(self,folder,mirrors):
        self.folder=folder
        self.mirrors=mirrors.resolve()
        self.freeze=read(folder/'freeze.json')
        self.questions=read(folder/'questions.json')
        self.repos=read(folder/'repos.json')
        require(self.freeze['input']==digest(folder/'questions.json') and
                self.freeze['repos']==digest(folder/'repos.json') and
                self.freeze['tasks'].keys()==self.questions.keys(),'changed manifest')
        self.env=dict(PATH='/usr/bin:/bin',GIT_ALLOW_PROTOCOL='file',GIT_CONFIG_GLOBAL='/dev/null',
                      GIT_CONFIG_NOSYSTEM='1',ATLAS_MIRRORS=str(self.mirrors))
        for r in self.repos.values():
            root=(self.mirrors/r['mirror']).resolve()
            require(root.is_relative_to(self.mirrors) and root.is_dir() and
                    re.fullmatch('[0-9a-f]{40}',r['commit']),'missing locked repository')

    @lru_cache(maxsize=512)
    def lines(self,repo,name):
        info=self.repos[repo]
        require(not Path(name).is_absolute() and '..' not in Path(name).parts,'invalid path')
        raw=subprocess.check_output(['git','-C',str(self.mirrors/info['mirror']),'show','--no-textconv',
                                     info['commit']+':'+name],env=self.env,stderr=subprocess.PIPE,timeout=30)
        return raw.decode(errors='replace').split('\n')

    def payload(self,key,wide):
        task=self.questions[key]
        n=int(key)
        require(1<=n<=40,'outside frozen cohort')
        frozen=self.freeze['tasks'][key]
        answer=self.folder/'ABCD'[(n-1)//10]/(key+'.json')
        receipt=self.folder/'logs'/(key+'.jsonl')
        require(frozen['answer']==digest(answer) and frozen['log']==digest(receipt),'unsealed investigation')
        log=[json.loads(s) for s in receipt.read_text().splitlines()]
        require(log and log[0]['repo']==task['repos'][0] and len(log)<=32 and
                sum(e['size'] for e in log)<=80000,'investigation limit')
        for i,e in enumerate(log,1):
            k=e['repo']
            require(e['n']==n and e['idx']==i and k in task['repos'] and e['op'] in ('s','g') and
                    e['commit']==self.repos[k]['commit'],'cross-case or revision leakage')
            if e['op']=='s':
                file,lo,hi=e['args']
                lines=self.lines(k,file)
                raw='\n'.join(f'{j} {lines[j-1]}' for j in range(int(lo),min(int(hi),len(lines))+1)).encode()
                require(hashed(raw)==e['sha256'] and len(raw)==e['size'],'changed read')
        claims=read(answer)['claims']
        stub={}
        pool=[]
        for k in sorted(task['repos']):
            repo=self.repos[k]
            pool.append(dict(id=k,url='https://'+repo['mirror'],commit=repo['commit'],ref=repo['commit']))
            src={}
            for c in claims:
                for v in c['refs']:
                    match=re.fullmatch(r'(\d+):(\d+)-(\d+)',v)
                    require(match,'invalid reference')
                    i,a,b=map(int,match.groups())
                    require(1<=i<=len(log) and log[i-1]['op']=='s','not a read')
                    e=log[i-1]
                    if e['repo']!=k:
                        continue
                    file,lo,hi=e['args']
                    lines=self.lines(k,file)
                    require(1<=int(lo)<=a<=b<=min(int(hi),len(lines)),'quote outside read')
                    name='r'+v.replace(':','_')
                    if wide:
                        name='r'+str(i)
                        a,b=int(lo),min(int(hi),len(lines))
                        if b==len(lines) and not lines[-1]:
                            b-=1
                    body=name+' '+file+'\n'+''.join(str(j)+' '+(
                        '<redacted>' if REDACT.search(lines[j-1]) else lines[j-1])+'\n' for j in range(a,b+1))
                    src[name]=dict(file=file,start=a,end=b,hash=hashed(body.encode()))
            if src:
                events=[e for e in log if e['repo']==k]
                finding=dict(text='本轮本仓调查已读取以下位置，跨仓行为仍需单独核实。',refs=list(src))
                report=dict(sources=src,findings=[finding],calls=len(events),
                            bytes=sum(e['size'] for e in events),cost=0.0)
                stub[k]=dict(commit=repo['commit'],report=report)
        packet=dict(repos=pool,question=task['question'],entry=task['repos'][0],
                    hints=task['hints'],stub=dict(answers=stub))
        return json.dumps(packet,ensure_ascii=False).encode()

    def replay(self,build,verify):
        require(re.fullmatch('[A-Za-z0-9_-]+',build),'invalid build')
        binary=self.folder/build
        out=self.folder/'runs'/build
        meta=dict(binary=digest(binary),freeze=digest(self.folder/'freeze.json'))
        if verify:
            require(meta==read(out/'meta.json'),'build drift')
        else:
            out.mkdir(parents=True,exist_ok=False)
            emit(out/'meta.json',meta)
        for key in self.questions:
            for window in ('exact','wide'):
                path=out/f'{window}-{key}.json'
                packet=self.payload(key,window=='wide')
                if verify:
                    require(read(path)['input']==hashed(packet),'packet drift')
                else:
                    raw=subprocess.check_output([binary],input=packet,env=self.env,timeout=240)
                    emit(path,dict(n=int(key),input=hashed(packet),result=json.loads(raw)))
        require(meta['binary']==digest(binary),'build replaced while running')
        print(build,len(self.questions)*2,'sealed inputs')


if __name__=='__main__':
    parser=argparse.ArgumentParser()
    parser.add_argument('folder',type=Path)
    parser.add_argument('mirrors',type=Path)
    parser.add_argument('builds',nargs='+')
    parser.add_argument('--check',action='store_true')
    args=parser.parse_args()
    os.umask(0o077)
    host=Playback(args.folder.resolve(),args.mirrors)
    for build in args.builds:
        host.replay(build,args.check)
