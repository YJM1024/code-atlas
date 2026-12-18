"""Reproduce the independent observations without adding tests to product packages.
The Go overlay is expected to fail on rc1. The result is a diagnostic, not a release check.
"""
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]
probes = HERE/'probes'
environment = {k:v for k,v in os.environ.items()
               if k in ('HOME','USER','PATH','GOCACHE','TMPDIR','GOROOT','LANG')}
environment.update(GIT_ALLOW_PROTOCOL='file', GOPROXY='off', GOTOOLCHAIN='local')
replace = {}
for src in sorted(probes.glob('*.go.txt')):
    pkg = src.read_text().splitlines()[0].split()[1]
    if pkg not in ('analysis','semantic','raa'):
        raise ValueError(pkg)
    dst = ROOT/'internal'/pkg/('audit_'+src.name.removesuffix('.txt').lower())
    if dst.exists():
        raise FileExistsError(dst)
    replace[str(dst)] = str(src)

with tempfile.TemporaryDirectory() as tmp:
    path = Path(tmp)/'overlay.json'
    path.write_text(json.dumps({'Replace':replace}))
    run = subprocess.run(['go','test','-count=1','-v','-overlay='+str(path),
        '-run','^Test(IndA|Independent[BD]|CContractCounterexamples|CDispatch|CPartialPeer|CReread|CDepth|CMixed)',
        './internal/analysis','./internal/semantic','./internal/raa'],
        cwd=ROOT,env=environment,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,text=True)
    print(run.stdout, end='',flush=True)
    if 'build failed' in run.stdout or '=== RUN' not in run.stdout:
        raise RuntimeError('probes did not run')
subprocess.run([sys.executable,'-B',str(probes/'D_probe_report.py')], cwd=ROOT,
               env=environment,check=True)
sys.exit(run.returncode)
