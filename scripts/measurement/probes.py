"""Run frozen external Go examples. Promote diagnostic-only logs to assertions."""
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[2]
AUDIT = ROOT/'docs/changes/CA-INTEL-01/audit/probes'
LOCK = ROOT/'docs/changes/CA-LOOP-01/baseline.json'
PATTERNS = {
    'P2': '^Test(IndA(ScopeControls|Partial|SemanticCases|SDKProjection)|IndependentB)',
    'P3': '^Test(CContractCounterexamples|CDispatch|CPartialPeer|CReread|CDepth|CMixed|IndependentD34)',
    'P4': '^Test(IndARemovalBaseline|IndependentD35)',
}


def run(stage):
    lock = json.loads(LOCK.read_bytes())['inputs']
    overlay = {}
    for path in sorted(AUDIT.glob('*.go.txt')):
        package = path.read_text().splitlines()[0].split()[1]
        if hashlib.sha256(path.read_bytes()).hexdigest()!=lock[str(path.relative_to(ROOT))]:
            raise ValueError('audit source changed')
        target = ROOT/'internal'/package/('audit_'+path.stem.lower())
        if target.exists():
            raise ValueError('shadowed overlay')
        overlay[str(target)]=str(path)
    if len(overlay)!=6:
        raise ValueError('incomplete probe set')
    env={k:v for k,v in os.environ.items() if k in ('HOME','USER','PATH','GOCACHE','TMPDIR','GOROOT','LANG')}
    env.update(GIT_ALLOW_PROTOCOL='file',GOPROXY='off',GOTOOLCHAIN='local')
    with tempfile.TemporaryDirectory() as tmp:
        config=Path(tmp)/'overlay.json'
        config.write_text(json.dumps({'Replace':overlay}))
        proc=subprocess.run(['go','test','-count=1','-v','-overlay='+str(config),'-run',PATTERNS[stage],
            './internal/analysis','./internal/semantic','./internal/raa'],cwd=ROOT,env=env,
            text=True,stdout=subprocess.PIPE,stderr=subprocess.STDOUT)
    print(proc.stdout)
    proc.check_returncode()
    passed=re.findall(r'^--- PASS: (\w+)',proc.stdout,re.M)
    if len(passed) < {'P2':13,'P3':8,'P4':2}[stage]:
        raise ValueError(f'incomplete coverage {passed}')
    if stage=='P3':
        pairs=re.findall(r'correct=(\w+) state=(\S+)',proc.stdout)
        if (len(pairs)!=10 or sum(k=='false' for k,v in pairs)!=6 or
                any(v!=('blocked' if k=='false' else 'review') for k,v in pairs) or
                not re.search(r'contradictory pair checks=.*State:blocked',proc.stdout)):
            raise ValueError('independent claim checks diverged')
    if stage=='P4' and 'after 26 paths removed, removed=26' not in proc.stdout:
        raise ValueError('lost manifest after eviction')
    print(stage,len(passed),'passed')


if __name__=='__main__':
    for phase in sys.argv[1:] or PATTERNS:
        run(phase)
