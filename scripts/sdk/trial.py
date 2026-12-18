"""Freeze and run input-only trials. Never imports a reviewer or loads an answer key."""
import argparse
from concurrent.futures import ThreadPoolExecutor, wait, FIRST_COMPLETED
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent/'raa'))
from bench import FROZEN, check_quota, read_key

UNSEEN = 'b983ab6bf25e9e87bdc18147ef4ec2f5893a8c8904dec5642e6d6a5ddf44df62'


def sha(b):
    return hashlib.sha256(b).hexdigest()


def repo(t):
    r = t['request']
    return dict(id=r['repo'], url='https://'+t['mirror'], ref=r['commit'], commit=r['commit'])


def inputs(path):
    raw = path.read_bytes()
    digest = sha(raw)
    if digest not in (FROZEN, UNSEEN):
        raise ValueError('dataset not frozen')
    return json.loads(raw), digest


def run(args):
    tasks, data_hash = inputs(args.tasks)
    fingerprint = {p.name: sha(p.read_bytes()) for p in (args.binary, HERE/'worker.py', HERE/'syntax.py')}
    fingerprint['tasks'] = data_hash
    key = None if args.modes == ['preflight'] else read_key(args.env_file)
    if key is None and args.modes != ['preflight']:
        raise ValueError('missing credential')
    args.out.mkdir(mode=0o700, parents=True, exist_ok=True)
    stamp = args.out/'freeze.json'
    if not stamp.exists():
        stamp.write_text(json.dumps(fingerprint, indent=2))
    if fingerprint != json.loads(stamp.read_bytes()):
        raise ValueError('changed build or tasks')
    env = dict(PATH='/usr/bin:/bin', ATLAS_MIRRORS=str(args.mirrors.resolve()))
    if key:
        env['OPENAI_API_KEY'] = key
    queue = []
    done_pre = set()
    for i, (name, t) in enumerate(tasks.items()):
        for mode in args.modes[i%len(args.modes):]+args.modes[:i%len(args.modes)]:
            if mode == 'workflow' and not name.endswith('a'):
                continue
            if mode == 'preflight':
                if t['mirror'] in done_pre:
                    continue
                done_pre.add(t['mirror'])
            target = args.out/mode/(name+'.json')
            if target.exists():
                continue
            task = t['request']
            repos = [repo(t)]
            if mode == 'workflow':
                # Include every authorized repository in this system. Do not identify the answer repository.
                group = task['repo'].split('/')[0]
                matches = {s['request']['repo']: repo(s) for s in tasks.values()
                           if s['request']['repo'].split('/')[0] == group}
                repos = [matches[k] for k in sorted(matches)]
            goal = dict(repos=repos, entry=task['repo'], question=task['question'], hints=task['hints'],
                        allow=task['allow'], deny=task['deny'], python=sys.executable, worker=str(HERE/'worker.py'),
                        mode='structure' if mode.startswith('repeat') else mode)
            queue.append((target, goal))

    def execute(item):
        target, goal = item
        target.parent.mkdir(exist_ok=True)
        raw = json.dumps(goal, ensure_ascii=False, sort_keys=True).encode()
        proc = subprocess.run([str(args.binary.resolve())], env=env, input=raw, capture_output=True, timeout=520)
        if proc.returncode:
            raise RuntimeError('trial process '+str(proc.returncode))
        r = json.loads(proc.stdout)
        r['requestHash'] = sha(raw)
        with target.open('x') as f:
            json.dump(r, f, ensure_ascii=False)
        print(target.parent.name, target.stem, r['status'], round(r.get('seconds', 0), 2),
              (r.get('report') or {}).get('turns', '-'), flush=True)
        # Dispatch wraps typed SDK failures. Distinguish exhausted task budgets
        # from provider outages when deciding whether to stop the next batch.
        tasks = r.get('workflow', {}).get('taskReports') or []
        return (tasks[-1].get('code') if tasks else None) or r['status']

    failures = 0
    queue = iter(queue[:args.limit])
    with ThreadPoolExecutor(max_workers=args.jobs) as pool:
        active = set()
        while True:
            check_quota(args.flow)
            while len(active) < args.jobs and (next_item := next(queue, None)):
                active.add(pool.submit(execute, next_item))
            if not active:
                break
            done, active = wait(active, return_when=FIRST_COMPLETED)
            for future in done:
                status = future.result()
                failures = failures+1 if status in ('provider', 'unavailable', 'checkout_unavailable') else 0
                if failures >= 4:
                    raise RuntimeError('repeated operational failures')


if __name__ == '__main__':
    os.umask(0o077)
    ap = argparse.ArgumentParser()
    for flag in ('binary', 'tasks', 'out', 'mirrors', 'env-file', 'flow'):
        ap.add_argument('--'+flag, type=Path, required=flag not in ('env-file','flow'))
    ap.add_argument('--jobs', type=int, default=4, choices=range(1,17))
    ap.add_argument('--limit', type=int)
    ap.add_argument('--modes', nargs='+', required=True,
                    choices=['preflight','text','structure','workflow','repeat2','repeat3'])
    run(ap.parse_args())
