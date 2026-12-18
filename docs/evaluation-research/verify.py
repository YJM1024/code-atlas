"""Verify the exact reader, cross-check raw Markdown, local links and independent calculations."""
from html.parser import HTMLParser
from pathlib import Path
from urllib.parse import urlsplit,unquote
from collections import Counter,defaultdict
import json, re, sys
from build import ROOT, build, pages, digest, rel, key, MarkdownIt
sys.path.insert(0,str(ROOT/'quality'))
from checks import check
from replay import require, compute

class Reader(HTMLParser):
    def __init__(self):
        super().__init__()
        self.doc=None
        self.links=[]
        self.ids=[]
        self.sections={}
        self.body=defaultdict(list)
        self.counts=defaultdict(Counter)
        self.inside=False
    def handle_starttag(self,tag,attrs):
        a=dict(attrs)
        if 'id' in a:self.ids.append(a['id'])
        if tag=='section':
            self.doc=a['data-src']
            self.sections[self.doc]=(a['id'],a['data-sha'])
        if tag=='article':self.inside=True
        if self.inside:self.counts[self.doc][tag]+=1
        if tag=='a':self.links.append(a['href'])
        if tag in ('script','img','iframe','source','link'):
            require(not a.get('src') and not a.get('href'),'external asset')
    def handle_endtag(self,tag):
        if tag=='article':self.inside=False
    def handle_data(self,s):
        if self.inside:self.body[self.doc].append(s)

def no_space(x):return re.sub(r'\s+','',''.join(x))
def source_content(src):
    vals=[]
    tags=Counter()
    for t in MarkdownIt('commonmark',{'html':False}).enable(['table','strikethrough']).parse(src):
        if t.type=='inline':
            for c in t.children:
                if c.type in ('text','code_inline','html_inline'): vals.append(c.content)
                if c.type=='link_open':tags['a']+=1
        elif t.type in ('fence','code_block'):vals.append(t.content)
        elif t.nesting==1 and not t.hidden:tags[t.tag]+=1
    return no_space(vals),tags

def inspect():
    book=ROOT/'report.html'
    html=book.read_text()
    require(html==build(),'stale renderer')
    reader=Reader()
    reader.feed(html)
    order=pages()
    require(list(reader.sections)==[rel(p) for p in order],'out of order')
    require(len(reader.ids)==len(set(reader.ids)),'duplicate id')
    require(len(order)==54,'article count')
    require({p.stem for p in (ROOT/'domains').glob('*.md')}=={f'{i:02d}' for i in range(1,25)},'domains')
    overview=(ROOT/'landscape/overview.md').read_text()
    require(len(set(re.findall(r'domains/(\d\d)\.md',overview)))==24,'topic coverage')
    require(len([l for l in overview.splitlines() if l.startswith('|') and 'domains/' in l])==14,'areas')
    urls=set(); repository=set(); links=Counter()
    for href in reader.links:
        u=urlsplit(href)
        if u.scheme:
            require(u.scheme in ('http','https') and u.hostname and not re.search(r'\s',href),'malformed URL '+href)
            urls.add(href);links['external']+=1
        elif not u.path:
            require(u.fragment in reader.ids,'unresolved anchor '+href);links['inside']+=1
        else:
            target=(ROOT/unquote(u.path)).resolve()
            require(target.is_relative_to(ROOT.parents[1]) and (target.is_file() or target==ROOT/'quality/verification.json'),'missing local link '+href)
            repository.add(href);links['local']+=1
    for p in order:
        k=rel(p);s=p.read_text()
        require(reader.sections[k]==(key(p),digest(p)),k+' SHA')
        require(not re.search('待完善|正在检查同源|(?:turn\\d+(?:view|search))|TODO|TBD|/Users/|/private/tmp',s),k+' editorial check')
        if p.parent.name=='domains':
            require(len(s)>1100 and s.count('](http')>=2 and '## ' in s,k+' missing evidence')
        raw,tags=source_content(s)
        require(no_space(reader.body[k])==raw,k+' text mismatch')
        for tag in ('h1','h2','h3','p','table','td','th','li','a'):
            require(reader.counts[k][tag]==tags[tag],k+' tag '+tag)
        require(tags['h1']==1,k+' heading count')
        cols=None
        for number,line in enumerate(s.splitlines(),1):
            if not line.startswith('|'):cols=None;continue
            n=len(re.split(r'(?<!\\)\|',line))-1
            if cols is None:cols=n
            require(n==cols,k+' malformed Markdown table row '+str(number))
    evidence=check()
    require(json.loads((ROOT/'quality/replay.json').read_text())==json.loads(json.dumps(compute(),default=str)),'replay drift')
    observation=json.loads((ROOT/'quality/observation.json').read_text())
    require([q['status'] for q in observation['trials']]==['pass','pass','observe','observe','unmeasured','inapplicable','unmeasured'],'version-specific probes')
    deep={}
    identities=[]
    for p in (ROOT/'papers').glob('*.md'):
        rows=[l for l in p.read_text().splitlines() if re.match(r'^(?:\| *\*\*|### |\*\*)[SCTA]L\d\d\b',l)]
        first=set();deep[p.stem]=0
        for line in rows:
            code=re.search(r'[SCTA]L\d\d',line)[0]
            if code in first:continue
            first.add(code)
            url=re.search(r'\]\((https?://[^)#]+)',line)[1]
            identities.append(url.replace('/pdf/','/abs/').removesuffix('.pdf'))
            if re.search(r'· 甲|\| A，|\*\*正文\*\*|^### SL',line):deep[p.stem]+=1
    require(len(identities)==len(set(identities))==104,'paper count or repeated primary identifier')
    require(sum(deep.values())==65,'depth')
    tools=''.join(x.read_text() for x in (ROOT/'projects').glob('*.md'))
    slots=[f'{prefix}P{i:02d}' for prefix,n in [('A',7),('C',6),('T',3),('S',5)] for i in range(1,n+1)]
    require(all(x in tools for x in slots),'walkthrough entry')
    browser=json.loads((ROOT/'quality/browser.json').read_text())
    require(digest(book)==browser['sha256'] and not browser['errors'] and not browser['requests'],'stale browser evidence')
    require([v['width'] for v in browser['views']]==[1440,390,320],'views')
    for v in browser['views']:
        require(v['visited']==v['nav']==v['articles']==len(order) and not any(v[k] for k in ('bad','broken','narrow','links','blank')),'layout')
        require(v['tables']==sum(x['table'] for x in reader.counts.values()) and v['external']==links['external'],'dom')
        require(v['search'] and v['history'] and v['conditionalRates'] and v['filter'].startswith('1/54'),'interaction')
    evaluations=[]
    for l in (ROOT/'quality/acceptance.md').read_text().splitlines():
        cells=l.strip('|').split('|')
        if len(cells)!=5 or not cells[1].endswith('%'):continue
        weight=int(cells[1][:-1]);marks=list(map(int,cells[2].split('、')))
        require(len(marks)==5 and all(n in (0,14,18,20) for n in marks),'grade vector')
        require(sum(marks)==int(cells[3])>=95,'dimension score')
        evaluations.append([cells[0],weight,sum(marks)])
    require([e[1] for e in evaluations]==[10,15,15,15,15,10,15,5],'weights')
    total=sum(w*s for _,w,s in evaluations)/100
    require(total>=95 and f'{total:.1f}/100' in (ROOT/'quality/acceptance.md').read_text(),'score')
    result=dict(report_sha256=digest(book),articles=len(order),topics=24,areas=14,
                tables=browser['views'][0]['tables'],links=dict(links),unique_external=len(urls),
                unique_local=len(repository),reading=deep,source_walkthroughs=slots,
                checks=evidence,author_assessment=evaluations,weighted_score=total,
                browser_widths=[v['width'] for v in browser['views']],
                scope='Structural and arithmetic verification. Source interpretation and marks are editorial review.',
                markdown={rel(p):digest(p) for p in order})
    (ROOT/'quality/verification.json').write_text(json.dumps(result,ensure_ascii=False,indent=2)+'\n')
    print(json.dumps({k:v for k,v in result.items() if k not in ['markdown','source_walkthroughs']},ensure_ascii=False,indent=2))
if __name__=='__main__':inspect()
