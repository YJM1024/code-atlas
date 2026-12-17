"""Static acceptance for the Markdown, embedded evidence and reading copy."""
import re,json,hashlib,base64
from pathlib import Path
from bs4 import BeautifulSoup
from build import BASE,files,anchors,MD,checksum,keys,labels,render
from collections import Counter

html=(BASE/'report.html').read_text()
d=BeautifulSoup(html,'html.parser')
assert not d.select('[src],link[rel=stylesheet],iframe,object')
assert not re.search(r'@@(?:NAV|CONTENT)@@|/private/tmp/|/Users/|NEEDS CLARIFICATION|file://',html)
ids=[a['id'] for a in d.select('[id]')]
assert len(ids)==len(set(ids))
assert {a['href'][1:] for a in d.select('nav a')}==set(anchors.values())
assert len(d.select('article section'))==len(files)==20
assert set(f.resolve() for f in BASE.rglob('*.md') if '.venv' not in f.parts)==set(files)
def norm(s):return re.sub(r'\s+','',s)
for path,k,l in zip(files,keys,labels):
    sec=d.find(id=anchors[path])
    assert sec['data-sha']==checksum(path)
    assert render(path,k,l) in html,(path,'out of date')
    md=BeautifulSoup(MD.render(path.read_text()),'html.parser')
    # The cover replaces the title/date of the Markdown index only.
    blocks=md.select('p,td,th,h2,h3,pre')
    if k=='00':blocks=blocks[1:]
    body=norm(sec.get_text())
    for elem in blocks:
        assert norm(elem.get_text()) in body,(path,str(elem)[:100])
    assert not any(x.get_text().strip().startswith('|') for x in sec.select('p')),(path,'table')
for a in d.select('a[href]'):
    h=a['href']
    if h.startswith('#'):assert h[1:] in ids,h
    elif h.startswith('data:'):
        assert base64.b64decode(h.partition(',')[2])==next((BASE/'experiments').rglob(a['download'])).read_bytes()
    else:assert h.startswith(('https://','http://')),h
for a in d.select('[data-path]'):
    assert (BASE.parents[1]/a['data-path']).is_file(),a['data-path']
assert len(set(a['download'] for a in d.select('a[download]')))==9
assert len(d.select('#ch-E tbody tr'))==121
assert len({x.select_one('a')['href'].lower() for x in d.select('#ch-E tbody tr')})==121
assert len(d.select('#ch-H tbody tr'))==31
assert len(set(re.findall(r'arxiv.org/abs/([0-9.]+)',str(d.select_one('#ch-D')))))==32
assert len(re.findall(r'^\| P\d\d ',files[15].read_text(),re.M))==32
assert len(d.select('#ch-G table')[2].select('tbody tr'))==40
assert len(d.select('#ch-11 table')[-1].select('tbody tr'))==10
allr=[json.loads((BASE/'experiments'/r).read_text()) for r in ('retrieval.json','retrieval-2.json','retrieval-3.json')]
for rec in allr:
    assert len(rec['rows'])==160
    assert rec['counts']['regular']==21184
    assert rec['counts']['skipped']==739 and rec['counts']['windows']==328244
    for mode,t in zip(('q','rg','fts','expand'),([0,1,4],[6,29,40],[8,33,41],[8,32,52])):
        sub=[r for r in rec['rows'] if r['mode']==mode]
        assert len(sub)==40 and sum(x['n'] for x in sub)==131
        assert [sum(x['hits'][i] for x in sub) for i in range(3)]==t
        assert all(0<=z['hits'][0]<=z['hits'][1]<=z['hits'][2]<=z['n'] for z in sub)
        assert all(0<=z['entry5']<=min(z['hits'][1],z['entry_n']) for z in sub)
        assert sum(x['entry_n'] for x in sub)==75
bind=json.loads((BASE/'experiments/binding.json').read_text())['sites']
assert [v['Line'] for v in bind]==[9,10,11,12,13,15]
assert bind[0]['Declaration']==bind[3]['Declaration']==bind[4]['Declaration'] and bind[4]['Index']==[0,0]
assert len({v['Declaration'] for v in bind[:3]})==3 and not bind[-1]['Declaration']
j=json.loads((BASE/'experiments/calls.json').read_text())
assert j['files']==136 and [j['real'][m]['candidates'] for m in ['grep','ts','sg']]==[106,73,73]
for mode in ['grep','ts','sg']:
    assert j['real'][mode]['consistent'] and j['real'][mode]['covered']==14
print(json.dumps(dict(sections=len(files),ids=len(ids),tables=len(d.select('table')),sources=len(set(x['href'] for x in d.select('a[href^="http"]'))),files=9,items=480,sha256=checksum(BASE/'report.html'))))
