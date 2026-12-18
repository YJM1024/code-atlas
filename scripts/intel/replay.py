"""Read only frozen single-repository observations. Scoring runs separately."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import csv
from hashlib import sha256
import json
import os
from pathlib import Path
import subprocess

ROOT = Path(__file__).resolve().parents[2]
REF = ROOT/'docs/changes/CA-SDK-01/r1/runs/rc1/raw'


def digest(path):
    return sha256(path.read_bytes()).hexdigest()


def main():
    parser = argparse.ArgumentParser()
    for key in ('binary','data','mirrors','out'):
        parser.add_argument('--'+key, type=Path, required=True)
    args = parser.parse_args()
    os.umask(0o077)
    tasks_file = args.data/'public-inputs/tasks.json'
    freeze = json.loads((REF/'manifest.json').read_bytes())
    if digest(tasks_file) != freeze['freeze']['public']['tasks'] or digest(REF/'public.csv') != freeze['evidence']['public.csv']:
        raise ValueError("input drift")
    tasks = json.loads(tasks_file.read_bytes())
    with (REF/'public.csv').open() as f:
        hashes = {r['task']:r['recordHash'] for r in csv.DictReader(f) if r['mode']=='structure'}
    args.out.mkdir(parents=True,exist_ok=False)
    (args.out/'freeze.json').write_text(json.dumps(dict(tasks=digest(tasks_file),build=digest(args.binary),driver=digest(Path(__file__)))))
    results = args.out/'workflow'
    results.mkdir()
    def run(name):
        req = tasks[name]['request']
        group = req['repo'].split('/')[0]
        pool = {}
        for record in tasks.values():
            r = record['request']
            if r['repo'].split('/')[0] == group:
                path = (args.mirrors/record['mirror']).resolve()
                if not path.is_relative_to(args.mirrors.resolve()) or not path.is_dir():
                    raise ValueError("no local mirror")
                pool[r['repo']] = dict(id=r['repo'],url='https://'+record['mirror'],commit=r['commit'],ref=r['commit'])
        stub = {}
        for t in (name,name[:-1]+'b'):
            r = tasks[t]['request']
            path = args.data/'public/structure'/(t+'.json')
            if digest(path)!=hashes[t] or r['allow']!=['.'] or r['deny']:
                raise ValueError("fixture mismatch")
            stub[r['repo']] = dict(commit=r['commit'], report=json.loads(path.read_bytes())['report'])
        payload = dict(repos=[pool[k] for k in sorted(pool)], question=req['question'],entry=req['repo'],
                       hints=req['hints'],stub=dict(answers=stub))
        result = subprocess.run([args.binary.resolve()],input=json.dumps(payload).encode(),capture_output=True,
                    timeout=150,env=dict(ATLAS_MIRRORS=str(args.mirrors.resolve()),PATH='/usr/bin:/bin',GIT_ALLOW_PROTOCOL='file'))
        if result.returncode:
            raise ValueError((name,result.stderr[:250]))
        obj = json.loads(result.stdout)
        (results/(name+'.json')).write_bytes(result.stdout)
        return obj['status'],obj['missing']
    with ThreadPoolExecutor(max_workers=3) as pool:
        rows=list(pool.map(run,sorted(t for t in tasks if t.endswith('a'))))
    print(len(rows),'jobs',sum(x=='ok' for x,_ in rows),'candidates',sum(z for _,z in rows),'missing observations')


if __name__ == '__main__':
    main()
