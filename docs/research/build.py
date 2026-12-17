"""Build the complete offline reading copy. All source text stays in Markdown."""
from base64 import b64encode
from html import escape
from pathlib import Path
from urllib.parse import unquote
from itertools import chain
from bs4 import BeautifulSoup
from markdown_it import MarkdownIt
import hashlib, json, re

BASE=Path(__file__).resolve().parent
MD=MarkdownIt('commonmark',{'html':False}).enable('table')
files=[BASE/'README.md',*sorted(BASE.glob('[0-9]*.md')),*sorted(BASE.glob('projects/*.md')),
       BASE/'papers/论文与评测综述.md', BASE/'references/项目清单.md',
       BASE/'experiments/README.md',BASE/'experiments/逐题统计.md',BASE/'references/源码复核.md']
keys=['00',*(f'{i:02}' for i in range(1,12)),*list("ABCDEFGH")]
labels=['决策摘要','问题与行业全景','技术路线','重点项目对比','单仓分析 Agent','订单限额案例','跨仓与知识图谱',
        '事实与证据复核','实测与评测方案','当前系统差距','架构与技术选型','后续建设路线','产品与工作流',
        '智能体与检索','语义与跨仓实现','论文与评测综述','公开仓库清单','实验方法与复现','逐题统计','源码复核索引']
assert len(files)==len(labels)==len(keys)==20
anchors={p:'ch-'+k for p,k in zip(files,keys)}
def checksum(p):return hashlib.sha256(p.read_bytes()).hexdigest()
def datafile(p):
    media='application/json' if p.suffix=='.json' else 'text/plain'
    return 'data:'+media+';base64,'+b64encode(p.read_bytes()).decode()
def diagram(title,items,note):
    return '<figure class="steps"><figcaption>'+title+'</figcaption><div class="lane">'+''.join(
        '<div><em>'+f'{i:02}'+'</em><b>'+label+'</b><span>'+txt+'</span></div>'
        for i,(label,txt) in enumerate(items,1))+'</div><small>'+note+'</small></figure>'
def matrix():
    rows=json.loads((BASE/'experiments/retrieval.json').read_text())['rows']
    v={m:[sum(x['hits'][i] for x in rows if x['mode']==m) for i in range(3)] for m in ['rg','fts','expand']}
    return '''<figure class="plot" id="budget"><figcaption>调节每仓窗口上限，比较命中区间</figcaption>
    <div class="switch" role="group" aria-label="每仓候选上限">'''+''.join(f'<button data-k="{i}" aria-pressed="{str(i==1).lower()}">前 {n} 个</button>' for i,n in enumerate((1,5,20)))+'</div>'+''.join(
        f'<div class="bar" data-v="{",".join(map(str,v[m]))}"><span>{name}</span><i><s style="width:{v[m][1]/60*100}%"></s></i><b>{v[m][1]}</b></div>'
        for m,name in zip(v,['文本检索','BM25','BM25 加扩词']))+'''<small id="delta" aria-live="polite">扩词后减少 1 个命中。每组共 131 个参考区间，横轴上限 60。</small></figure>'''
def baseline():
    return '''<figure class="plot base"><figcaption>131 项参考中，缺失与部分定位各占 37 项</figcaption>
    <div class="split"><b>57</b><b>37</b><b>37</b></div><div class="legend"><span>充分可核</span><span>部分定位</span><span>未定位</span></div>
    <small>来自 M18 首轮公开复核。这里计算局部事实，完整作答另行计分。</small></figure>'''
figs={
'01':baseline(),
'04':diagram('一次调查怎样结束',[('拆分问题','写出待证条件'),('找候选','明确入口与别名'),('读原文','核实数据和出口'),('试反例','查相反分支'),('交回结果','列明依据和缺口')],'若缺少关键材料，回到检索。若授权或预算不足，保留局部结论并停止。'),
'05':diagram('一次拒付沿调用链怎样传播',[('订单仓','读取总额 A'),('支付仓','比较 0 与上界'),('支付仓','调用授权保存'),('订单仓','拒绝后抛出异常'),('后续路径','配送和订单保存中止')],'只表示默认同步路径。支付端保存调用与最终提交是不同判断。'),
'08':matrix(),
'10':diagram('推荐的职责边界',[('统一入口','网页 · CLI · API'),('工作流','定范围与派工'),('单仓宿主','模型与只读工具'),('证据整理','合并两端与反例'),('授权审批','确认版本与差异')],'补查从证据整理返回工作流，单仓引擎不能跨仓授权。监控发现变化时重新创建候选。'),
'11':diagram('建议的先后依赖',[('M22–23','逐项对账和对照'),('M24','结构与类型'),('M25–26','跨仓与复核'),('M27','增量和恢复'),('M28','独立验收')],'拟议顺序。任一前置能力未证实，保留上一版基线。')}
def render(path,k,lab):
    soup=BeautifulSoup(MD.render(path.read_text()),'html.parser')
    h=soup.h1
    title=h.get_text()
    if k=='00':
        h.decompose()
        soup.p.decompose()
    else:
        h.string=re.sub(r'^(?:附录 )?(?:[A-H]|[0-9]{2})[ ·　]+','',title)
    for a in soup.select('a[href]'):
        link=a['href']
        if link.startswith(('https://','http://')):
            a['rel']='noopener noreferrer'
            a['target']='_blank'
        elif link.startswith('#'):pass
        else:
            dest=(path.parent/unquote(link.split('#')[0])).resolve()
            if dest in anchors:a['href']='#'+anchors[dest]
            elif dest.is_relative_to(BASE) and dest.suffix in ('.py','.json','.go'):
                a['download']=dest.name;a['href']=datafile(dest)
            else:
                assert dest.exists(),dest
                del a['href'];a.name='button';a['class']='source'
                a['title']='项目内文件路径'
                a['data-path']=str(dest.relative_to(BASE.parents[1]))
    for i,sub in enumerate(soup.select('h2,h3'),1):
        sub['id']=f'ch-{k}-{i}'
    for t in soup.select('table'):
        t.wrap(soup.new_tag('div',attrs={'class':'scroll','tabindex':'0','role':'region','aria-label':'数据表格，可横向滚动'}))
    if k!='00' and len(soup.select('h2'))>=4:
        rail=soup.new_tag('div',attrs={'class':'subnav','aria-label':'本节直达'})
        for sub in soup.select('h2'):
            link=soup.new_tag('a',href='#'+sub['id'])
            link.string=sub.get_text().split(' · ')[0]
            rail.append(link)
        soup.h1.insert_after(rail)
    doc=str(soup)
    if k in figs:doc=doc.replace('</p>','</p>'+figs[k],1)
    if k=='00':
        doc='''<div class="hero"><div class="eyebrow">CODE ATLAS　/　研究报告　 ·　 2026.12.17</div>
        <h1>从定位代码<br>到证明业务结论<span>。</span></h1>
        <div class="deck">代码图谱同类项目调研与开发建设建议</div>
        <div class="stats">'''+''.join('<div><b>'+str(n)+'</b><span>'+t+'</span></div>' for n,t in
          [(121,'公开仓库'),(37,'重点对象'),(14,'源码机制'),(32,'研究论文'),(5,'实测工具')])+'''</div></div>'''+doc
    else:doc='<div class="folio">'+('研究附录' if k.isalpha() else '研究正文')+'　/　'+k+'</div>'+doc
    if k=='F':
        assets=sorted(p for p in (BASE/'experiments').rglob('*') if p.suffix in ('.json','.py'))
        doc+='<h2 id="downloads">实验文件下载</h2><div class="downloads">'+''.join(
          '<a download="'+p.name+'" href="'+datafile(p)+'">'+p.name+' ↧</a>' for p in assets)+'</div>'
    return f'<section id="ch-{k}" data-label="{lab}" data-src="{path.relative_to(BASE)}" data-sha="{checksum(path)}">'+doc+'</section>'
def build():
    nav=[];content=[]
    for i,(k,lab,p) in enumerate(zip(keys,labels,files)):
        if i in (0,4,8,12):nav.append('<div class="group">'+{0:'总览与对标',4:'核心机制',8:'实证与决策',12:'研究附录'}[i]+'</div>')
        nav.append(f'<a href="#ch-{k}"><em>{k}</em>{lab}</a>')
        content.append(render(p,k,lab))
    doc=(BASE/'reader.html.in').read_text().replace('@@NAV@@',''.join(nav)).replace('@@CONTENT@@','\n'.join(content))
    (BASE/'report.html').write_text(doc)
    print('report.html',len(files),'sections',len(doc.encode()),'bytes')
if __name__=='__main__':build()
