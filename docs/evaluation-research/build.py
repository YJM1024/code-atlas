"""Single-file offline reader. Markdown and replay.json are the only content inputs."""
from pathlib import Path
from html import escape
from hashlib import sha256
from urllib.parse import urlsplit, unquote
from markdown_it import MarkdownIt
import json, re, posixpath

ROOT=Path(__file__).resolve().parent
GROUPS={'':'阅读指南','atlas':'项目建议','landscape':'行业全景','domains':'二十四个专题','frameworks':'标准与框架','metrics':'指标字典','methodology':'评测方法','comparisons':'横向比较','benchmarks':'基准与数据集','projects':'工具与实现','papers':'研究文献','references':'证据与索引','quality':'验收与复核'}
def rel(p): return p.relative_to(ROOT).as_posix()
def key(p): return 'paper-'+rel(p)[:-3].replace('/','-')
def digest(p): return sha256(p.read_bytes()).hexdigest()
def pages():
    seq=[]
    first=['README','review','history','roadmap','protocol','experiments','rubric','acceptance','rebuild']
    for group in GROUPS:
        seq.extend(sorted((ROOT/group).glob('*.md'),key=lambda p:(first.index(p.stem) if p.stem in first else 99,p.name)))
    if set(seq)!=set(ROOT.rglob('*.md')): raise ValueError('unmapped pages')
    return seq
def render(p):
    parser=MarkdownIt('commonmark',{'html':False}).enable(['table','strikethrough'])
    toks=parser.parse(p.read_text())
    for token in toks:
        for child in token.children or []:
            if child.type!='link_open': continue
            link=child.attrGet('href')
            u=urlsplit(link)
            if u.scheme:
                if u.scheme not in ('https','http'): raise ValueError(link)
                child.attrSet('rel','noreferrer noopener')
                child.attrSet('target','_blank')
            elif u.path:
                other=(p.parent/unquote(u.path)).resolve()
                if not other.is_file() and other not in {ROOT/'report.html',ROOT/'quality/browser.json', ROOT/'quality/verification.json'}: raise ValueError((rel(p),link))
                if other.is_relative_to(ROOT) and other.suffix=='.md':
                    child.attrSet('href','#'+key(other))
                elif other==ROOT/'report.html':
                    child.attrSet('href','#paper-README')
                else:
                    child.attrSet('href',posixpath.normpath(posixpath.join(posixpath.dirname(rel(p)),link)))
                    child.attrSet('class','repo')
                    child.attrSet('title','随仓库查阅 · '+unquote(u.path))
    html=parser.renderer.render(toks,parser.options,{})
    return html.replace('<table>','<div class="scroll" tabindex="0" role="region" aria-label="表格，可横向滚动"><table>').replace('</table>','</table></div>')
def build():
    order=pages()
    nav=[]; body=[]
    for category,title in GROUPS.items():
        section=[x for x in order if x.parent==ROOT/category]
        if not section:continue
        nav.append(f'<details open><summary>{title}<span>{len(section)}</span></summary>')
        for p in section:
            i=order.index(p)
            name=p.read_text().splitlines()[0].removeprefix('# ').replace('**','')
            if '[' in name:name=re.sub(r'\[([^]]+)\]\([^)]+\)',r'\1',name)
            nav.append(f'<a href="#{key(p)}">{escape(name)}</a>')
            extra='<div id="cross"></div>' if p.stem=='history' and category=='atlas' else ''
            body.append(f'<section id="{key(p)}" data-src="{rel(p)}" data-sha="{digest(p)}"><header>{title}　 /　{escape(rel(p))}</header><article>{render(p)}</article>{extra}</section>')
        nav.append('</details>')
    matrix=json.loads((ROOT/'quality/replay.json').read_text())['workflow']['peerCandidate']
    return (ROOT/'reader.html.in').read_text().replace('@@NAV@@',''.join(nav)).replace('@@BODY@@','\n'.join(body)).replace('@@MATRIX@@',json.dumps(matrix,sort_keys=True))
if __name__=='__main__':
    html=build()
    (ROOT/'report.html').write_text(html)
    print(len(pages()),'articles',len(html.encode()),'bytes')
