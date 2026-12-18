"""Exploratory paired host timing. One pair at a time, no answer regrading."""
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from statistics import mean, median
import argparse
import os
import json
import subprocess

from benchmark import require
from offline import Playback, hashed, emit, read, digest


def paired(host,current):
    data={}
    builds=['before',current]
    locks={b:digest(host.folder/b) for b in builds}
    def run(b):
        env=dict(host.env,GOMAXPROCS='3')
        body=json.loads(subprocess.check_output([host.folder/b],env=env,input=packet,timeout=240))
        original=read(host.folder/'runs'/b/f'exact-{key}.json')
        def stages(v):
            return [(j['repo'],j['stage']) for j in v['workflow']['taskReports']]
        require(hashed(packet)==original['input'] and stages(body)==stages(original['result']) and
                body['status']==original['result']['status'],'execution drift')
        return body['seconds']
    with ThreadPoolExecutor(max_workers=2) as pool:
        for key in host.questions:
            packet=host.payload(key,False)
            builds.reverse()
            times=dict(zip(builds,pool.map(run,builds)))
            data[f'P{int(key):02}']=dict(input=hashed(packet),before=times['before'],after=times[current])
    require(all(digest(host.folder/b)==locks[b] for b in builds),'changed executable')
    summary={}
    for field in ['before','after']:
        values=[r[field] for r in data.values()]
        summary[field]=dict(mean=round(mean(values),3),median=round(median(values),3))
    return dict(mode='paired-exact',maxProcsPerHost=3,builds=locks,tasks=data,stats=summary)


if __name__=='__main__':
    p=argparse.ArgumentParser()
    p.add_argument('folder',type=Path)
    p.add_argument('mirrors',type=Path)
    p.add_argument('candidate')
    p.add_argument('out',type=Path)
    args=p.parse_args()
    os.umask(0o077)
    result=paired(Playback(args.folder.resolve(),args.mirrors),args.candidate)
    emit(args.out,result)
    print(result['stats'])
