"""Project metric registry and frozen baseline. No model or network."""
from decimal import Decimal
from fractions import Fraction
import json
from hashlib import sha256
import re
from pathlib import Path

HERE = Path(__file__).resolve().parent
CHANGES = HERE.parent / 'changes'


def baseline():
    def load(path):
        return json.loads((CHANGES / path).read_text(encoding='utf-8'))
    old = load("CA-PRO-01/r1/runs/rc3/raw/public.json")['public']['scores']['total']
    a = load("CA-RAA-01/r1/runs/sol-01/raw/scores.json")
    b = load("CA-SDK-01/r1/runs/rc1/raw/public.json")
    w = load("CA-SDK-01/r1/runs/rc1/raw/workflow.json")
    lines = [
        "# V1.0 历史基线 · 自动复算",
        "",
        "M18 静态任务三轮完成 {launched} 次中的 {completed} 次，必要区间命中 {anchors}/{required}，该口径只统计位置。".format(**old),
        "",
        "|公开集|M05.1|M05.2|M05.3 秒|M05.4 美元|M05.5|M07.1|M07.2|",
        "|---|---|---|---|---|---|---|---|"]
    for name, src, key, mode in [('M21 原成绩',a,'engines','sdk'),
                                  ('M21 同评',b,'totals','m21'),
                                  ('M27 文本',b,'totals','text'),
                                  ('M27 结构',b,'totals','structure')]:
        t, s = src[key][mode], src['sides']['b'][mode]
        lines.append(("|"+name+"|{readHits}/{facts}|{full}/{tasks}|{mean}|{meanUsd}|"+
                      f"{s['E']}/{s['facts']}|"+ "{E}/{facts}|{paired}/40|").format(**t))
    lines.extend(["", "M27 单入口调度（40 题，每题一个目标协作仓）", "",
                  "M06.1 为 {peerScheduled}/40，M06.2 为 {additional}/{jobs}，M06.4 为 {fullHits}/40，M06.5 为 {candidate}/40，M06.6 为 {protocol}/40，M06.7 为 {status[budget]}/40。".format(**w),
                  "", "N0、M06.3 和未列出的指标无同口径基线。M21 计入进程启动，M27 从固定仓就绪起计时，两版工具预算也不同。原始记录见 [M18](../changes/CA-PRO-01/README.md)、[M21](../changes/CA-RAA-01/README.md)、[M27](../changes/CA-SDK-01/README.md)。"])
    return '\n'.join(lines)+'\n'


def cards():
    return [tuple(cell.strip() for cell in line.strip('|').split('|'))
            for line in (HERE / 'README.md').read_text().splitlines()
            if line.startswith('|M')]


def contracts():
    """Expand the historical catalogue into explicit typed V2 contracts."""
    rows = cards() + [('N0','终判','Q01','P0','可信解答率','独立可信题/全部有效题','观察','adjudication')]
    result = {}
    for code, domain, quality, rank, name, formula, target, source in rows:
        kind = {'M05.3':'mean','M05.4':'mean','M11.2':'mean','M10.2':'p95'}.get(
            code, 'count' if code in {'M07.3','M09.1','M12.1','M12.3','M12.4'} else 'ratio')
        unit = {'M05.3':'s','M05.4':'USD','M11.2':'min','M10.2':'s'}.get(
            code,'件' if kind=='count' else '比例')
        need = {'p95':'samples','mean':'sum,n','count':'count','ratio':'subset,total'}[kind]
        result[code] = dict(version='2.0', code=code, domain=domain, quality=quality,
            rank=rank, name=name, source=source, kind=kind, unit=unit, inputs=need,
            population=formula.rsplit('/',1)[-1], formula=formula, target=target,
            empty='inapplicable', missing='unmeasured', invalid='reject',
            action='observe' if target=='观察' else 'block' if rank=='P0' else 'review')
    return result


def _number(value, integer=False):
    if isinstance(value,bool) or not isinstance(value,(float,int,Decimal)):
        raise ValueError('无效数值')
    number = Decimal(str(value))
    if not number.is_finite() or number < 0 or integer and number != int(number):
        raise ValueError('观测应非负有限，计数须为整数')
    return number


def score(code, numerator=None, denominator=None, *, source):
    row = contracts().get(code)
    if not row:
        raise ValueError('未知指标 ' + code)
    kind, target = row['kind'], row['target']
    def done(state, value=None):
        return dict(code=code,version='2.0',state=state,value=value,unit=row['unit'])
    if source != row['source'] or numerator is None:
        return done('unmeasured')
    if kind in {'count','p95'} and denominator is not None:
        raise ValueError('计数或分位不接受外部分母')
    if kind=='p95':
        if not isinstance(numerator,(list,tuple)):
            raise ValueError('缺少原始序列')
        values=sorted(_number(v) for v in numerator)
        if not values:
            return done('inapplicable')
        return done('observe',float(values[(95*len(values)-1)//100]))
    n=_number(numerator,kind!='mean')
    if kind!='count' and denominator is None:
        return done('unmeasured')
    d=Decimal(1) if kind=='count' else _number(denominator,True)
    if (kind=='ratio' and n>d) or (not d and n):
        return done('reject')
    if not d:
        return done('inapplicable')
    value=float(n/d)
    if target=='观察':
        return done('observe',value)
    limit=Fraction(target[1:].rstrip('%')) * int(d) / (100 if target.endswith('%') else 1)
    ok={'≥':n>=limit,'≤':n<=limit,'=':n==limit}[target[0]]
    return done('pass' if ok else 'fail',value)


def evaluate(code, numerator=None, denominator=None, *, source):
    return score(code,numerator,denominator,source=source)['state']


def registry():
    ids, dimensions = {'N0'}, set()
    for fields in cards():
        if len(fields)!=8 or not all(fields):
            raise ValueError('指标卡缺列')
        code, _, quality, rank, _, _, target, _ = fields
        if (not re.fullmatch(r'M\d\d\.[1-9]\d*',code) or code in ids
                or rank not in {'P0','P1','P2'} or not re.fullmatch(r'观察|[≥≤=]\d+(?:\.\d+)?%?',target)):
            raise ValueError('非法指标 '+code)
        ids.add(code)
        dimensions.add(quality)
    if (len(ids) != 38 or dimensions != {f'Q{i:02}' for i in range(1,13)}
        or {k[:3] for k in ids-{'N0'}}!={f'M{i:02}' for i in range(1,13)}):
        raise ValueError('维度或领域缺失')
    return ids


def check(plan=None):
    ids=registry()
    if baseline()!=(HERE/'baseline.md').read_text():
        raise ValueError('历史基线发生变化，请复核口径和原始记录')
    if plan:
        rows=json.loads((plan/'metrics.json').read_bytes())
        doc=json.loads((plan/'plan.json').read_bytes())
        key=doc.get('change','')+'/'+doc.get('revision','')
        locked=json.loads((HERE/'bindings.json').read_bytes()).get(key)
        if not locked or any(sha256((plan/f).read_bytes()).hexdigest()!=locked.get(f)
                             for f in ['plan.json','metrics.json']):
            raise ValueError('未审定或改写的任务指标绑定')
        expected={r['id'] for r in doc['tasks']}
        if rows['version']=='2.0':
            ids=ids | {'Q.freeze','Q.contract','Q.cohort','Q.trace','Q.review'}
        elif rows['version']!='1.0':
            raise ValueError('未知指标版本')
        if set(rows['tasks'])!=expected:
            raise ValueError('任务与指标绑定不完整')
        for k,v in rows['tasks'].items():
            if not (all(isinstance(v.get(field), list) and v[field]
                        and all(isinstance(item, str) and item in ids for item in v[field])
                        for field in ('primary', 'guard'))
                    and all(isinstance(v.get(field), str) and v[field].strip()
                            for field in ('baseline', 'target'))):
                raise ValueError('任务缺指标或目标 '+k)
    return len(registry())
