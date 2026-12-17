"""Transparent scoring of project notes. A failed content check prevents grading."""
import re
from pathlib import Path
from collections import Counter
from urllib.parse import urlsplit

def evidence(path):
    src=path.read_text()
    pid=path.stem
    no=int(pid[1:])
    tier=re.search(r' · ([SAB]) 级',src)[1]
    raw=src.split('## 定位与背景',1)[1]
    links=set(re.findall(r'\]\((https://[^)]+)\)',raw))
    assert len(links)>=2 and '2026-12-18' in raw,pid
    blocks={k:rawpart.strip() for k,rawpart in re.findall(r'^## ([^\n]+)\n([\s\S]*?)(?=^## |\Z)',src,re.M)}
    required={'定位与背景','使用与原理','优势与局限','借鉴与取舍','资料与版本'}
    if tier in 'SA':required.add('架构与同类比较')
    if tier=='S':required.add('源码走读')
    assert set(blocks)==required and len(re.findall('^## ',src,re.M))==len(required),pid
    for k,v in blocks.items():
        t=re.sub(r'\]\([^)]+\)',']',v)
        assert len(t)>18 and (k=='资料与版本' or len(re.findall('[一-龥]',t))>=25),(pid,k)
    assert re.search('不|勿|避|放弃|拒绝|排除|无法|禁|暂缓|舍弃|切忌|别把|无须|无需',blocks['借鉴与取舍']),pid
    if tier=='S':
        walk=blocks['源码走读']
        code=set(re.findall(r'/blob/(?:[0-9a-f]{40}|v?\d+\.\d+\.\d+)/([^#)]+)',walk))
        assert len(code)>=2,(pid,code)
        assert any(re.search(r'test|/issues/|/pull/|/t/t\d+',url,re.I) for url in links),pid
    # Implementation origin and source diversity concern the evidence, not the vendor's quality.
    vendor=122<=no<=134 or 143<=no<=145
    domains={urlsplit(url).hostname for url in links}
    versioned=bool(re.search(r'/(?:[0-9a-f]{40}|v?\d+\.\d+(?:\.\d+)?|R4_34)(?:/|\)|#)|文件标识|blob [0-9a-f]{8}',raw)) and not vendor
    single=vendor or (len(domains)==1 and tier!='S')
    limited=bool(re.search('维护.{0,8}未|未.{0,7}维护|未.{0,5}支持期|维护期限|支持周期未|长期支持范围未|未见承诺|未承诺固定|未核实当前更新',raw))
    notes=[]
    if limited:notes.append('维护')
    if vendor:notes.append('产品')
    if no in (132,143):notes.append('授权')
    if single:notes.append('来源')
    if not versioned:notes.append('快照')
    scores=[100-2*limited,100-2*vendor,100-2*single,100-2*(no in (132,143)),100-2*single-2*(not versioned)]
    return tier,blocks,links,scores,notes

def inspect(root):
    pages=sorted((root/'projects').glob('P*.md'))
    assert [p.stem for p in pages]==['P%03d'%n for n in range(1,146)]
    paragraphs={};records={}
    for p in pages:
        tier,b,links,scores,notes=evidence(p)
        for k in b:
            if k=='资料与版本':continue
            text=re.sub(r'\]\([^)]+\)',']',b[k])
            for chunk in text.split('\n'):
                s=''.join(re.findall('[一-龥]',chunk))
                if len(s)>38:
                    assert s not in paragraphs,(p.name,k,paragraphs.get(s))
                    paragraphs[s]=p.name
        records[p.stem]=[tier,len(links),scores,notes]
    assert Counter(v[0] for v in records.values())==dict(S=20,A=48,B=77)
    return records
if __name__=='__main__':
    r=inspect(Path(__file__).resolve().parent)
    print(len(r),Counter(min(v[2]) for v in r.values()),Counter(n for v in r.values() for n in v[3]))
