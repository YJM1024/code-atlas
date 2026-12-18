"""Read-only probes of the local metric registry. Run from this checkout, never transmit inputs."""
import sys, json
from hashlib import sha256
from pathlib import Path
ROOT=Path(__file__).resolve().parents[1]
if __name__=='__main__':
    sys.dont_write_bytecode=True
    sys.path.insert(0,str(ROOT.parent/'metrics'))
    import atlas_metrics as m
    paths=['docs/metrics/README.md','docs/metrics/atlas_metrics.py','docs/metrics/test_metrics.py',
           'docs/metrics/baseline.md','docs/changes/CA-INTEL-01/r1/metrics.json','docs/代码智能分析引擎设计.md',
           'docs/sdd/QUALITY.md','.specify/memory/constitution.md','scripts/intel/replay.py',
           'scripts/intel/replay/main.go','scripts/sdk/workflow_report.py']
    trials=[('M05.4',.04,None,'usage'),('M05.3',20,None,'finish'),('M06.2',9,None,'dispatch'),
            ('M06.2',9,8,'dispatch'),('M06.1',36,None,'dispatch'),('M03.1',0,0,'resolve'),('N0',40,40,'read')]
    result={'sha256':{p:sha256((ROOT.parents[1]/p).read_bytes()).hexdigest() for p in paths},'trials':[]}
    for code,x,n,source in trials:
        try: z=m.evaluate(code,x,n,source=source)
        except ValueError as e: z='ValueError '+str(e)
        result['trials'].append(dict(metric=code,numerator=x,denominator=n,source=source,status=z))
    print(json.dumps(result,indent=2,ensure_ascii=False))
