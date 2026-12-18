"""Second-round cross-review. Compile the locked synthetic fixtures through Go overlay."""
from pathlib import Path
import json
import os
import subprocess
import tempfile
from benchmark import require
from export import ROOT, CHANGE, read, digest


def run():
    fixtures=CHANGE/'independent'
    overlay={}
    for key,meta in read(fixtures/'checks.json').items():
        path=fixtures/meta['file']
        target=(ROOT/key).resolve()
        require(path.resolve().parent==fixtures and target.is_relative_to(ROOT/'internal')
                and not target.exists() and digest(path)==meta['hash'],'fixture drift')
        overlay[str(target)]=str(path)
    require(len(overlay)==7,'incomplete fixtures')
    env={k:v for k,v in os.environ.items() if k in ('HOME','USER','PATH','GOCACHE','TMPDIR','GOROOT','LANG')}
    env.update(GIT_ALLOW_PROTOCOL='file',GOPROXY='off',GOTOOLCHAIN='local')
    with tempfile.TemporaryDirectory() as tmp:
        p=Path(tmp)/'overlay.json'
        p.write_text(json.dumps({'Replace':overlay}))
        subprocess.run(['go','test','-count=1','-v','-overlay='+str(p),'-run','^Test(PeerC|DIndependent)',
                        './internal/semantic','./internal/intel','./internal/resource','./internal/analysis'],
                       cwd=ROOT,env=env,check=True)


if __name__=='__main__':
    run()
