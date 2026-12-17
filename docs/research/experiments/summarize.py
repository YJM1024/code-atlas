"""Recompute all counts from the stored probe outputs. Does not need the cases."""
import json,statistics,math
from pathlib import Path
def load(name):
    return json.loads(Path(name+'.json').read_text())
a,b,c=(load(name) for name in ['retrieval','retrieval-2','retrieval-3'])
v=load('calls')
def stable(x):return [{k:r[k] for k in r if k!='ms'} for r in x['rows']]
assert stable(a)==stable(b)==stable(c)
assert all(x['cases_sha256']==a['cases_sha256'] and x['index_sha256']==a['index_sha256'] for x in (b,c))
rows=a['rows']
labels={'q':'仅问题 FTS','rg':'问题和线索 rg','fts':'问题和线索 FTS','expand':'FTS 加跨仓扩词'}
for m in labels:
    assert len({r['case'] for r in rows if r['mode']==m})==40
    assert sum(r['n'] for r in rows if r['mode']==m)==131
def rate(n,tot):return f'{n} / {tot}'
def table(t,rs):
    lines.append('| '+' | '.join(t.split())+' |')
    lines.append('|'+'---|'*len(t.split()))
    for row in rs:
        assert len(row)==len(t.split())
        lines.append('| '+' | '.join(map(str,row))+' |')
    lines.append('')
lines=['# 附录 G　检索逐题结果与语法探针计量','',
       '固定 40 题，每种方法三轮。剔除耗时后各题记录相同。下列命中取首轮，时延取三轮共 120 次，P95 用最近秩。程序启动、语料准备及冷缓存条件不同，时延不能推算生产成本。','',
       '## 相同窗口数上限下的表现','',
       '每个候选窗口长至多 12 行。K 是每仓上限。命中按任一窗口与参考区间在同仓同文件相交计算。入口和协作来自题目的参考角色。返回窗口合计显示实际阅读候选量，不能仅凭 K 推断工作量相等。','']
tot=[]
for m,l in labels.items():
    r=[x for x in rows if x['mode']==m]
    ts=sorted(x['ms'] for j in (a,b,c) for x in j['rows'] if x['mode']==m)
    hits=[sum(x['hits'][i] for x in r) for i in range(3)]
    ent=sum(x['entry5'] for x in r)
    tot.append([l,*hits,ent,hits[1]-ent,sum(x['shown5'] for x in r),sum(x['hits'][1]>0 for x in r),sum(x['hits'][1]==x['n'] for x in r)])
    print(l,'mean / median / p95 ms',round(statistics.mean(ts),3),round(statistics.median(ts),3),ts[math.ceil(.95*len(ts))-1])
table('方法 K1 K5 K20 K5入口 K5协作 K5窗口 K5有命中题 K5全中题',tot)
lines+=['## 系统分层','','按每仓前 5 个窗口统计。每系统 5 题。各行中最后两列为扩词前后的每仓前 20 个窗口。','']
systems=[]
for s in dict.fromkeys(x['system'] for x in rows):
    rr=[x for x in rows if x['system']==s]
    systems.append([s,sum(x['n'] for x in rr if x['mode']=='q')]+[sum(x['hits'][k] for x in rr if x['mode']==m) for k,m in [(1,m) for m in labels]+[(2,'fts'),(2,'expand')]])
table('系统 参考数 仅问题 rg FTS 扩词 FTS20 扩词20',systems)
lines+=['## 逐题记录','','各单元格按 K=1 / 5 / 20 展示命中区间数。只公开题号和汇总，不含题面、评分原文与路径。','']
out=[]
for q in sorted(set(x['case'] for x in rows)):
    rr={x['mode']:x for x in rows if x['case']==q}
    out.append([q,rr['q']['system'],rr['q']['n']]+[' / '.join(map(str,rr[m]['hits'])) for m in labels])
table('题号 系统 参考数 仅问题 rg FTS 扩词',out)
lines+=['## 调用语法实验','','同一组文件重复五次。已标点是预先从订单手册中选择的调用位置。另一个输入是有完整标签的合成样本。','']
out=[]
for group in ['real','fixture']:
    for name in ['grep','ts','sg']:
        r=v[group][name]
        out.append([group,name,r['candidates'],rate(r['covered'],r['labelled']),str(r['consistent']),'、'.join(map(str,r['ms']))])
table('输入 工具 候选 已标点命中 五次集合一致 每轮毫秒',out)
Path('逐题统计.md').write_text('\n'.join(lines)+'\n')
