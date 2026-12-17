"""Reconcile sources, article text and links, counts, scores and final browser artifact."""
import sys,json,re,hashlib,posixpath
from collections import Counter
from fractions import Fraction
from pathlib import Path
from urllib.parse import unquote,urlsplit
from markdown_it import MarkdownIt
from bs4 import BeautifulSoup
import build
from audit import inspect

ROOT=Path(__file__).resolve().parent
sha=lambda b:hashlib.sha256(b).hexdigest()
def norm(s):return re.sub(r'\s+','',s)
def url(p,x):
    u=urlsplit(x)
    if u.scheme:
        assert u.scheme=='https' and u.hostname and not any(k in x for k in ['turn0search','localhost','127.0.0.1','/Users/','/private/']),x
        return x
    if x=='report.html':return '#README'
    path=posixpath.normpath(posixpath.join(posixpath.dirname(p),unquote(u.path)))
    return '#'+ids[path]
def row(t):return [[x.get_text(strip=True) for x in r.select('td')] for r in t.select('tbody tr')]
def flat(table):return [[norm(c.get_text()) for c in r.select('th,td')] for r in table.select('tr')]
def papers():
    table=(ROOT/'papers/论文与评测综述.md').read_text()
    pairs=re.findall(r'^\| L(\d\d) \[.+?\]\(https://arxiv.org/abs/([0-9.]+)\)',table,re.M)
    assert [int(x) for x,y in pairs]==list(range(1,45)) and len(set(y for x,y in pairs))==44
    assert table.count('### 原文精读')==7
    return len(pairs)
srcs={f.relative_to(ROOT).as_posix():f for f in sorted(ROOT.rglob('*.md'))}
assert len(srcs)==195 and not (ROOT/'experiments').exists()
assert sha(srcs['quality/rubric.md'].read_bytes())=='7d502f38e0d5fe80f56b72f38474205f37daabe0f9b470b0678faa67fbfd47ea'
raw=(ROOT/'report.html').read_bytes()
assert raw==build.build().encode(),'report.html needs rebuilding'
doc=BeautifulSoup(raw.decode(),'html.parser')
assert not doc.select('script[src],img[src],link[href],iframe,object')
parts=doc.select('article section')
ids={s['data-source']:s['id'] for s in parts}
assert len(ids)==len(parts)==len(srcs) and set(srcs)==set(ids)
assert len({e['id'] for e in doc.select('[id]')})==len(doc.select('[id]'))
assert [x['href'] for x in doc.select('nav a')]==['#'+s['id'] for s in parts]
assert [int(s['data-group']) for s in parts]==sorted(int(s['data-group']) for s in parts)
assert Counter(s['data-group'] for s in parts)==dict(zip(map(str,range(10)),[1,3,16,146,8,8,1,5,3,4]))
assert all(doc.find(id=h[1:]) is not None for h in {a['href'] for a in doc.select('a[href^="#"]')})
parser=MarkdownIt('commonmark',{'html':False}).enable('table')
stats=Counter();manifest=[];ext=set()
for sec in parts:
    path=sec['data-source'];f=srcs[path];copy=sec.select_one('.copy')
    assert sha(f.read_bytes())==sec['data-sha']
    text=f.read_text()
    assert not re.search(r'||�|/private/tmp/|/Users/|/experiments/|turn\d+(?:search|view)\d+',text),path
    base=BeautifulSoup(parser.render(text),'html.parser')
    assert [(x.name,x.get_text()) for x in base.select('h1,h2,h3,h4')]==[(x.name,x.get_text()) for x in copy.select('h1,h2,h3,h4')],path
    assert len(base.find_all('h1'))==1
    assert [flat(x) for x in base.select('table')]==[flat(x) for x in copy.select('table')],path
    assert [url(path,x['href']) for x in base.select('a')]==[x['href'] for x in copy.select('a')],path
    assert len(re.findall(r'\]\(https://',text))==len(base.select('a[href^="https:"]')),path
    assert [x.get_text() for x in base.select('code:not(.language-flow)')]==[x.get_text() for x in copy.select('code')],path
    charts=base.select('.language-flow')
    assert len(charts)==len(copy.select('.flow')),path
    for chart,graph in zip(charts,copy.select('.flow')):
        steps=[x.split('|',1) for x in chart.get_text().strip().splitlines()]
        assert steps==[[x.b.get_text(),x.span.get_text()] for x in graph.select('.step')],path
        chart.replace_with(''.join(a+b for a,b in steps))
    assert norm(base.get_text())==norm(copy.get_text()),path
    assert not re.search(r'\]\(https?://|@@NAV@@|@@BODY@@',copy.get_text()),path
    for x in copy.select('a[href^="https:"]'):ext.add(x['href'])
    stats.update(articles=1,matching=1,headings=len(copy.select('h1,h2,h3,h4')),tables=len(copy.select('table')),diagrams=len(charts),external=len(copy.select('a[href^="https:"]')),internal=len(copy.select('a[href^="#"]')))
    manifest.append(dict(path=path,sha256=sec['data-sha'],text_sha256=sha(norm(copy.get_text()).encode()),id=sec['id']))
assert stats['matching']==195 and stats['diagrams']==9
records=inspect(ROOT)
def refs(s):return [a['href'][1:] for a in s.select('a[href^="#P"]')]
for css in ['#projects-00','#comparisons-06','#comparisons-07','#quality-projects']:
    assert sorted(refs(doc.select_one(css)))==list(records),css
for s in doc.select('[data-group="2"]'):
    assert len(set(x['href'] for x in s.select('a[href^="https:"]')))>=3
    assert refs(s)==[x['id'] for x in parts if x.get('data-d')==s['id'][-2:]],s['id']
for s in doc.select('[data-group="4"]'):
    assert len(s.select('a'))>=3,s['id']
first=doc.select_one('#references-01')
original={'P%03d'%i for i in [5,18,6,122,124,125,126,127,143,144,145,28,60,20,59,50,8,16,97,32,34,43,36,138,30,61,65,139,103,123,2,1,129,128,98,90,74]}
assert any(len(refs(group))==37 and set(refs(group))==original for group in first.find_all('ul'))
repos=row(first.table)
assert len(repos)==len(set(x[2] for x in repos))==121
assert sum(x[-1]=='是' for x in repos)==8
assert len(set(refs(first)))==145
archived={x[0].split()[0] for x in repos if x[-1]=='是'}
assert archived=={s['id'] for s in doc.select('section[data-d]') if '已归档，仅作历史参考' in s.get_text()}
files=row(doc.select_one('#references-02 table'))
assert len(files)==55 and len({x[0][:4] for x in files if x[0].startswith('P')})==20 and all(re.fullmatch('[0-9a-f]{40}',x[3]) for x in files)
for tr in doc.select('#references-02 tbody tr'):
    link=tr.select('a')[1]['href'].split('#')[0]
    dest=doc.find(id=tr.a['href'][1:])
    assert any(a['href'].split('#')[0]==link for a in dest.select('a')),link
sel=doc.select_one('#atlas-02 table')
assert [th.get_text() for th in sel.select('th')]=='能力 当前实现 外部候选 推荐项目 采用方式 推荐理由 预期收益 实施成本 风险 优先级'.split()
assert len(row(sel))==17 and all(len(r)==10 and all(r) for r in row(sel))
assert len(doc.select('section[data-group="5"]'))==8
pmin=100;allvec=[]
for r in row(doc.select('#quality-projects table')[1]):
    code=r[0].split()[0];tier,n,scores,notes=records[code]
    assert r[1]==tier and [int(i) for i in r[2:7]]==scores and int(r[7])==min(scores) and int(r[8])==n and r[9]==('、'.join(notes) or '无'),code
    allvec.extend(scores);pmin=min(pmin,min(scores))
assert len(allvec)==725 and pmin>=95
tabs=doc.select('#acceptance table')
primary=row(tabs[0]);secondary=row(tabs[1])
assert len(primary)==8 and len(secondary)==21
assert [x[0] for x in primary]=='覆盖 深入 项目质量 准确 横向比较 开发指导 文档 HTML'.split()
assert [int(x[1].strip('%')) for x in primary]==[15,20,15,15,10,10,5,10]
total=Fraction(0);lowest=100
rubric=srcs['quality/rubric.md'].read_text()
for label,w,rated,low in primary:
    details=[s for s in secondary if s[0]==label]
    assert f'- {label}（{w[:-1]}）'+'、'.join(s[1] for s in details) in rubric
    scores=[int(x[2]) for x in details]
    assert all(x>=95 for x in scores) and min(scores)==int(low)
    mean=Fraction(sum(scores),len(scores));lowest=min(lowest,mean)
    assert mean>=95 and f'{float(mean):.2f}'==rated
    total+=mean*int(w[:-1])/100
assert total>=95 and f'{float(total):.2f} / 100' in doc.select_one('#acceptance').get_text()
assert f'一级最低 {float(lowest):g}，二级最低 {min(int(x[2]) for x in secondary)}' in doc.select_one('#acceptance').get_text()
result=dict(sha256=sha(raw),counts=dict(**stats,unique_external=len(ext),papers=papers(),projects=len(records),source_files=len(files),project_subscores=len(allvec)),text_match='100%',total=str(total),display=f'{float(total):.2f}',minimum=pmin,manifest=manifest)
if '--preflight' not in sys.argv:
    browser=json.loads((ROOT/'browser.json').read_text())
    assert browser['sha256']==sha(raw) and browser['errors']==browser['http']==[],'Run the browser check on this build first'
    assert [v['width'] for v in browser['views']]==[1440,390]
    for view in browser['views']:
        assert view['jump']==len(parts) and view['tableCount']==stats['tables'] and view['diagrams']==stats['diagrams']
    (ROOT/'verification.json').write_text(json.dumps(result,indent=2,ensure_ascii=False)+'\n')
print({k:v for k,v in result.items() if k!='manifest'})
