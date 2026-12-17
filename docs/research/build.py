"""Build the complete standalone edition from the research Markdown tree."""
from pathlib import Path
from hashlib import sha256
from urllib.parse import unquote, urlsplit
from html import escape
import re, posixpath
from markdown_it import MarkdownIt

ROOT=Path(__file__).resolve().parent
engine=MarkdownIt('commonmark',{'html':False}).enable('table')
def docpath(p): return p.relative_to(ROOT).as_posix()
def anchor(p): return p.stem if p.stem.startswith('P') else ('papers' if p.parent.name=='papers' else (p.stem if p.parent==ROOT else p.parent.name+'-'+p.stem))
def title(p): return p.read_text().splitlines()[0].removeprefix('# ')
def project(p):
    if not re.fullmatch(r'P\d{3}',p.stem): return None
    s=p.read_text().splitlines()[2].split(' · ')
    return [s[1][2:4],s[2],s[3].split()[0]]
def pages(folder):
    return sorted((ROOT/folder).glob('*.md'),key=lambda p: ((project(p) or ['00'])[0],p.name))
def groups():
    return [('阅读指南',[ROOT/'README.md']),('一　行业全景',pages('industry')),('二　领域综述',pages('domains')),('三　项目全库',pages('projects')),('四　核心技术专项',pages('technologies')),('五　横向比较',pages('comparisons')),('六　论文研究',pages('papers')),('七　开发建设',pages('atlas')),('八　资料来源',pages('references')),('交付验收',[ROOT/'acceptance.md']+[ROOT/'quality'/x for x in ['rubric.md','projects.md','rebuild.md']])]
def link_for(p,href):
    parts=urlsplit(href)
    if parts.scheme:
        if parts.scheme!='https': raise ValueError(href)
        return href
    target=posixpath.normpath(posixpath.join(posixpath.dirname(docpath(p)),unquote(parts.path)))
    if target=='report.html': return '#README'
    if not (ROOT/target).is_file() or not target.endswith('.md'): raise ValueError((p,href))
    return '#'+anchor(ROOT/target)
def flow(tokens,idx,options,env):
    token=tokens[idx]
    if token.info!='flow':return MarkdownIt().renderer.rules['fence'](tokens,idx,options,env)
    chunks=[]
    for n,s in enumerate(token.content.strip().splitlines(),1):
        a,b=s.split('|',1)
        chunks.append(f'<span class="step" data-no="{n:02}"><b>{escape(a)}</b><span>{escape(b)}</span></span>')
    return '<button class="flow" type="button" title="放大流程图" aria-label="放大流程图">'+''.join(chunks)+'</button>'
engine.renderer.rules['fence']=flow
def render(p):
    src=p.read_text()
    tokens=engine.parse(src)
    for t in tokens:
        for k in t.children or ():
            if k.type=='link_open':
                href=link_for(p,k.attrGet('href'))
                k.attrSet('href',href)
                if href.startswith('https:'):k.attrSet('target','_blank');k.attrSet('rel','noopener noreferrer')
    page=engine.renderer.render(tokens,engine.options,{})
    page=page.replace('<table>','<div class="table" tabindex="0"><table>').replace('</table>','</table></div>')
    return page
def data(p):
    pr=project(p)
    return f' data-d="{pr[0]}" data-t="{pr[1]}" data-l="{pr[2]}"' if pr else ''
def navlink(p,label=''):
    pr=project(p)
    prefix=p.stem if pr or (p.stem.isdigit() and p.stem!='00') else ''
    return f'<a href="#{anchor(p)}"{data(p)}><small>{prefix}</small><span>{escape(label or title(p))}</span></a>'
def build():
    gs=groups()
    order=[p for lab,pp in gs for p in pp]
    assert set(order)==set(ROOT.rglob('*.md')) and len(order)==len(set(order))
    nav=[]; body=[]; dom={p.stem:title(p) for p in pages('domains')}
    types=sorted(set(project(p)[1] for p in pages('projects') if project(p)))
    def select(key,title,values):
        return f'<select aria-label="{title}" id="{key}"><option value="">{title}</option>'+''.join(f'<option value="{k}">{v}</option>' for k,v in values)+'</select>'
    for g,(label,pp) in enumerate(gs):
        if not g:nav.append(navlink(pp[0],label))
        else:
            nav.append(f'<details id="group{g}"'+(' open' if g in [1,2] else '')+f'><summary>{label}<em>{145 if g==3 else len(pp)}</em></summary>')
            if g==3:
                nav.append(navlink(pp[0],'全部项目对照表'))
                nav.append('<div id="filters"><input id="project" placeholder="项目名或编号" aria-label="项目名或编号">'+select('domain','全部领域',dom.items())+select('type','类型',zip(types,types))+select('level','深度',zip('SAB','SAB'))+'<output id="total">145 项</output><button id="reset">重置</button></div>')
                for d,dt in dom.items():
                    nav.append(f'<details class="sub"><summary>{d}　{dt}</summary>')
                    nav.extend(navlink(p) for p in pp[1:] if project(p)[0]==d)
                    nav.append('</details>')
            else:nav.extend(navlink(p) for p in pp)
            nav.append('</details>')
        for j,p in enumerate(pp):
            meta=f'{label}　/　{p.stem}' if p.stem.isnumeric() or project(p) else label
            if project(p):meta=f'三　项目全库　/　{dom[project(p)[0]]}　/　{p.stem}'
            src=escape(docpath(p));sha=sha256(p.read_bytes()).hexdigest()
            body.append(f'<section id="{anchor(p)}" data-source="{src}" data-sha="{sha}" data-group="{g}"{data(p)}><header><strong>{meta}</strong><span>{src}</span></header><div class="copy">{render(p)}</div></section>')
    return (ROOT/'reader.html.in').read_text().replace('@@NAV@@',''.join(nav)).replace('@@BODY@@','\n'.join(body))
if __name__=='__main__':
    (ROOT/'report.html').write_text(build())
    print('articles',len(list(ROOT.rglob('*.md'))))
