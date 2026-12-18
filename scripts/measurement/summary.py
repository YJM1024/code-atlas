"""Recompute the public decision view from sealed per-case observations, offline."""
import argparse
import math
import re
from collections import Counter
import json
from pathlib import Path
import statistics
import sys

from benchmark import pair,require
from export import read,write,ROOT,CHANGE,digest
sys.path.insert(0,str(ROOT/'docs/metrics'))
from atlas_metrics import evaluate,contracts


def rate(a,b):
    return f'{a}/{b}' if b else '不适用'


def metric(label,value,detail,state='observe'):
    return dict(label=label,value=value,detail=detail,state=state)


def group(id,title,*metrics):
    return dict(id=id,title=title,metrics=list(metrics))


def recount(folder):
    cases=read(folder/'cases.json')
    require(set(cases)=={f'P{i:02}' for i in range(1,41)},'task loss')
    events=read(folder/'events.json')
    require(events['runs']==80 and events['rows']>=events['runs'] and
            re.fullmatch('[0-9a-f]{64}',events['head']),'missing event chain')
    facts=Counter()
    for c in cases.values():
        require(c['required']>0 and all(type(c[k]) is int and c[k]>0 for k in
                ('reads','calls','claims','size','refs')) and c['reads']<=c['calls']<=32
                and c['size']<=80000,'missing verification context')
        require(len(c['grades'])==c['required'] and len(c['reviews'])==2,'fact denominator')
        require(len({c['reader'],*(v['actor'] for v in c['reviews'])})==3,'self-judgment')
        if c['agreement']:
            require(all(v['grades']==c['grades'] and v['extra']==c['extra'] and v['relation']==c['relation']
                        for v in c['reviews']),'misreported votes')
        else:
            require(c['decision']=='pending' and c['grades']=='U'*c['required'] and
                    c['relation']=='unknown','requires separate arbitration')
        facts.update(c['grades'])
    n=len(cases)
    count=sum(facts.values())
    require(count==131 and set(facts)<=set('ESPXU'),'fact set drift')
    study=dict(grades=dict(facts),necessary=count,full=sum(set(c['grades'])=={'E'} for c in cases.values()),
               extra=sum(c['extra'] for c in cases.values()),agreements=sum(c['agreement'] for c in cases.values()),
               relations=sum(c['relation']=='proved' for c in cases.values()),
               **{k:sum(c[k] for c in cases.values()) for k in ['reads','calls','claims','size','refs']})
    windows={}
    builds={}
    expected_events=0
    rows=[]
    for prefix,title in [('exact','精确引文'),('wide','完整窗口')]:
        series=read(folder/(prefix+'.json'))
        require(set(series)=={'before','index','scheduler','after'},'partial ablation')
        summary={}
        for mode,data in series.items():
            require(data.keys()==cases.keys(),'missing episode')
            require(len({r['build'] for r in data.values()})==1,'mixed builds')
            identity=next(iter(data.values()))['build']
            require(identity and builds.setdefault(mode,identity)==identity,'cross-window mode drift')
            for k,r in data.items():
                require(all(type(r[f]) is int and r[f]>=0 for f in ('jobs','done','extra','missing','blocked'))
                        and math.isfinite(r['seconds']) and r['seconds']>=0 and
                        0<=r['done']<=r['jobs'] and
                        ((mode in ('before','scheduler') and r['checkouts'] is None)
                         or (type(r['checkouts']) is int and r['checkouts']>0)),'invalid measurement')
                if mode=='after':
                    expected_events+=1+r['jobs']+4*r['done']
                require(r['family']==cases[k]['family'] and r['input']==series['before'][k]['input'],'input drift')
                require(0<r['jobs']<=3 and (not r['completed'] or r['started']) and
                        r['joint']==(r['completed'] and r['candidate']) and
                        0<=r['extra']<=r['jobs']-1-int(r['started']),'invalid job counts')
            summary[mode]=dict(**{k:sum(r[k] for r in data.values()) if all(
                          r[k] is not None for r in data.values()) else None for k in
                          ('started','completed','candidate','joint','jobs','extra','missing','checkouts')},
                          blocked=sum(r['blocked']>0 for r in data.values()),
                          medianHostSeconds=round(statistics.median(r['seconds'] for r in data.values()),3),
                          avgHostSeconds=round(statistics.mean(r['seconds'] for r in data.values()),3))
        before,after=series['before'],series['after']
        comparisons={field:pair(before,after,field) for field in ['started','completed','candidate','joint']}
        windows[prefix]=dict(modes=summary,pairs=comparisons)
        for key,x in sorted(after.items()):
            c=cases[key]
            stage,reason='独立终判','静态材料未验证部署，整题待独立终判'
            if not x['started']:
                stage,reason='派工','缺必要仓'
            elif not x['completed']:
                stage,reason='补查','必要仓未完成'
            elif not x['candidate'] or x['blocked']:
                stage,reason='验证','存在阻断或未形成候选'
            elif c['decision']!='pass':
                stage,reason='证据','独立读码未完整回答，详见逐项判定'
            elif x['missing']:
                stage,reason='补查','额外仓缺回放材料，保留未决'
            rows.append(dict(id=key,system=c['family'],window=title,before=before[key]['started'],
                             started=x['started'],completed=x['completed'],candidate=x['candidate'],
                             blocked=x['blocked'],grades=c['grades'],stage=stage,reason=reason,
                             relation='模拟静态双端支持' if c['relation']=='proved' else '待判',
                             decision='产品未测',cost='仅离线，无线上用量',trace=x['trace'][:16],
                             version=x['build']))
    checks=read(folder/'probes.json')
    exact=windows['exact']['modes']['after']
    wide=windows['wide']['modes']['after']
    require(events['rows']==expected_events and events.get('build')==builds['after'],'event scope')
    require(checks['wrong']==6 and checks['right']==4 and checks['batches']==3 and
            checks.get('source')=='independent-overlay' and checks.get('build')==builds['after'] and
            len(checks['cases'])==10 and len({c['case'] for c in checks['cases']})==10 and
            sum(not c['correct'] for c in checks['cases'])==checks['wrong'] and
            sum(c['correct'] and c['state']=='blocked' for c in checks['cases'])==checks['falseBlocks'] and
            sum(not c['correct'] and c['state']=='blocked' for c in checks['cases'])==checks['intercepted'],
            'unbound controls')
    state=lambda code,a,b: evaluate(code,a,b,source=contracts()[code]['source'])
    grades=state('M07.1',facts['E'],count)
    guards=dict(facts=grades,wrong=state('M08.1',checks['intercepted'],checks['wrong']),
                right=state('M08.2',checks['falseBlocks'],checks['right']),
                update=state('M10.1',checks['matched'],checks['batches']))
    for key,data in windows.items():
        summary=data['modes']['after']
        guards[key]=state('M06.1',summary['started'],n)
        for k,x in data['pairs'].items():
            guards[key+'-'+k]=state('M12.2',len(x['lost']),x['priorWins'])
    require(len({x['version'] for x in rows})==1,'cross-window build drift')
    result=dict(version='2.0',study=study,windows=windows,guards=guards,production={'N0':'unmeasured','M06.3':'unmeasured'})
    groups=[
        group('trust','可信解答与终判',metric('可信解答率','未测','无生产独立终判，不计算上下界','unmeasured'),
              metric('终判覆盖',rate(0,n),'仅本次公开回归，未做线上实验')),
        group('facts','必要事实与额外错误',metric('必要事实 E',rate(facts['E'],count),'子智能体静态答题，双评一致 '+rate(study['agreements'],n),grades),
              metric('全 E 题',rate(study['full'],n),f"发现额外错误 {study['extra']} 项")),
        group('dispatch','跨仓协作',metric('精确引文启动',rate(exact['started'],n),f"必要仓完成 {exact['completed']}，候选 {exact['candidate']}，同时满足 {exact['joint']}",guards['exact']),
              metric('完整窗口启动',rate(wide['started'],n),f"必要仓完成 {wide['completed']}，额外派工 {wide['extra']}",guards['wide']),
              metric('产品关系证成','未测','静态双端支持 '+rate(study['relations'],n)+'，没有产品端关系终判','unmeasured')),
        group('verify','证据验证',metric('已知错例阻断',rate(checks['intercepted'],checks['wrong']),'独立合成反例',guards['wrong']),
              metric('正确例误拦',rate(checks['falseBlocks'],checks['right']),'通过仅允许进入待审',guards['right'])),
        group('refresh','增量与过期',metric('冷热一致',rate(checks['matched'],checks['batches']),'限定本地影子比对批次',guards['update']),
              metric('过期事实暴露','未测','缺持续线上观测','unmeasured')),
        group('cost','合格任务成本',metric('每可信解答','未测','独立合格数及模型用量均缺失','unmeasured'),
              metric('线上费用覆盖',rate(0,n),'离线回放无新增付费 API 请求'))]
    view=dict(version='2.0',build=rows[0]['version'],scope='公开回归 · 子智能体静态调查与离线宿主回放',
              warnings=['未获生产准出。必要仓启动、候选和静态双评各自统计。','两种窗口共用 40 道题，不合并成 80 个独立样本。'],
              groups=groups,rows=rows)
    return result,view


if __name__=='__main__':
    parser=argparse.ArgumentParser()
    parser.add_argument('folder',type=Path)
    parser.add_argument('--check',action='store_true')
    args=parser.parse_args()
    result,view=recount(args.folder)
    for name,data in [('summary',result),('view',view)]:
        path=args.folder/(name+'.json')
        if args.check:
            require(read(path)==data,'summary drift')
        else:
            write(path,data)
    print(result['guards'])
    if set(result['guards'].values())!={'pass'}:
        raise SystemExit(1)
