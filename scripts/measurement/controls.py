"""Extract check outcomes from the independent, immutable overlay transcript."""
import re
from pathlib import Path
import sys
from benchmark import require
from export import digest,write


def controls(log,build):
    src=log.read_text()
    for phase,n in [('P2',13),('P3',8),('P4',2)]:
        require(f'{phase} {n} passed' in src,'incomplete probe stage')
    require('--- FAIL:' not in src,'failed controls')
    claims=re.findall(r'audit_d_probe_test.go:\d+: (\S+) correct=(\w+) state=(\w+)',src)
    require(len(claims)==10 and len({c[0] for c in claims})==10,'missing verification group')
    cold=re.findall(r'audit_d_probe_test.go:\d+: warm (\d+) ',src)
    require(cold==['0','1','2'],'missing cold check')
    return dict(transcript=digest(log),source="independent-overlay",build=build,wrong=sum(c=='false' for _,c,s in claims),
                intercepted=sum(c=='false' and s=='blocked' for _,c,s in claims),
                right=sum(c=='true' for _,c,s in claims),
                falseBlocks=sum(c=='true' and s=='blocked' for _,c,s in claims),
                matched=len(cold),batches=len(cold),cases=[dict(case=k,correct=c=='true',state=s)
                                                      for k,c,s in claims])


if __name__=='__main__':
    write(Path(sys.argv[2]),controls(Path(sys.argv[1]),digest(Path(sys.argv[3]))[:12]))
