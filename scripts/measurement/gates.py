"""Fail-closed engineering loop. Review logs and approvals live outside the evaluator."""
import re
from benchmark import require

ORDER=tuple(f'P{i}' for i in range(8))


def assess(history):
    """Fold immutable review attempts; a new build requires fresh evidence."""
    build=None
    accepted=[]
    discarded=[]
    failures=[]
    for row in history:
        stage=row['stage']
        require(isinstance(row['build'],str) and row['build'].strip(),'unbound build')
        if row['build']!=build:
            require(row['build'] and stage=='P0','new build must start at P0')
            build=row['build']
            accepted=[]
        i=ORDER.index(stage)
        require(i<=len(accepted),'upstream pending')
        discarded=accepted[i:]
        accepted=accepted[:i]
        okay=(row['primary']=='pass' and row['positive'] is True and row['negative'] is True
              and set(row['guards'])=={'M12.1','M12.2','M12.3','M12.4'}
              and all(x=='pass' for x in row['guards'].values())
              and row['author'] and row['reviewer'] and row['reviewer']!=row['author']
              and re.fullmatch('[a-f0-9]{64}',row['log']))
        if okay:
            accepted.append(stage)
        else:
            failures.append(dict(stage=stage,build=build,log=row['log']))
    return dict(build=build,passed=accepted,invalidated=discarded,failures=failures,
                next=ORDER[len(accepted)] if len(accepted)<len(ORDER) else None)


def admission(review,metrics,engineering,domain):
    """Read an already authenticated decision pair. Never issue an approval here."""
    from pathlib import Path
    import sys
    sys.path.insert(0,str(Path(__file__).resolve().parents[2]/'docs/metrics'))
    from atlas_metrics import contracts
    required={k for k,v in contracts().items() if v['rank']=='P0'}|{'M12.4','M12.2','M10.1','M08.2'}
    # An observation can be mandatory to collect without a numerical release threshold.
    missing=sorted(k for k in required if metrics.get(k)!=('observe' if k=='N0' else 'pass'))
    if metrics.get('build')!=review['build'] or metrics.get('source')!='independent-live':
        missing.append('independent-run')
    def valid(d):
        return (isinstance(d,dict) and d.get('build')==review['build'] and d.get('decision')=='approved'
                and d.get('reviewer') and re.fullmatch('[0-9a-f]{64}',d.get('receipt','')))
    approvals=bool(valid(engineering) and valid(domain)
                   and engineering['reviewer']!=domain['reviewer']
                   and engineering['receipt']!=domain['receipt'])
    eligible=review['next'] is None and review['passed']==list(ORDER) and not missing
    return dict(engineeringComplete=review['next'] is None,blockers=missing,
                approvals=approvals,release=eligible and approvals)
