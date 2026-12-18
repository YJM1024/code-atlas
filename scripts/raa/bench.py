"""Non-release, resumable paired evaluation. The runner never loads the oracle."""
import argparse
from concurrent.futures import ThreadPoolExecutor, wait, FIRST_COMPLETED
import json
import os
from pathlib import Path
import re
import subprocess
from agent import ENGINES, digest, encoded, run

FROZEN = '24a1a147f75b7575c02c72b30228881c947f45900f8a1d9dc0c6577b0ed62cfb'


def read_key(path):
    if not path:
        return os.environ.get('OPENAI_API_KEY')
    if path.is_symlink() or not path.is_file():
        raise ValueError('invalid key source')
    vals = re.findall(r"""(?m)^[\t ]*(?:export[ \t]+)?OPENAI_API_KEY[ \t]*=[ \t]*["']?(sk-[A-Za-z0-9_-]{20,})""", path.read_text())
    if len(set(vals)) != 1:
        raise ValueError('expected one key')
    return vals[0]


def check_quota(flow):
    if not flow:
        return
    q = json.loads(subprocess.check_output(['python3', '-B', str(flow), 'status']))
    if q['hold'] or not q['limits'] or min(t['remaining'] for t in q['limits']) <= 30:
        raise RuntimeError('quota stop')


def main():
    os.umask(0o077)
    ap = argparse.ArgumentParser()
    for k in ('root', 'mirrors', 'env-file', 'flow'):
        ap.add_argument('--'+k, type=Path, required=k in ('root', 'mirrors'))
    ap.add_argument('--limit', type=int, default=80, choices=range(1, 81))
    ap.add_argument('--jobs', type=int, choices=range(1, 13), default=3)
    ap.add_argument('--output', default='run')
    a = ap.parse_args()
    raw = (a.root/'tasks.json').read_bytes()
    if digest(raw) != FROZEN:
        raise ValueError('task set changed')
    key = read_key(a.env_file)
    if not key:
        raise ValueError('API key required')
    tasks = json.loads(raw)
    out = a.root/a.output
    out.mkdir(parents=True, exist_ok=True)
    mirrors = a.mirrors.resolve()
    queue = []
    for i, (name, task) in enumerate(list(tasks.items())[:a.limit]):
        for engine in ENGINES[i%3:]+ENGINES[:i%3]:
            dest = out/engine/(name+'.json')
            if dest.exists():
                if json.loads(dest.read_bytes())['inputHash'] != digest(encoded(task['request'])):
                    raise ValueError('mismatched results')
                continue
            queue.append((name, engine, dest))

    def execute(job):
        name, engine, dest = job
        t = tasks[name]
        path = (mirrors/t['mirror']).resolve()
        if not path.is_relative_to(mirrors):
            raise ValueError('scope')
        r = run(engine, t['request'], path, a.root/'raa', dest, key if engine != 'codex' else None, out/'stop')
        print(name, engine, r['status'], r['errors'], r['seconds'], len(r['events']),
              len(r.get('sources', {})), len(r['usage']), flush=True)
        return r['status']

    failures = dict.fromkeys(ENGINES, 0)
    with ThreadPoolExecutor(max_workers=a.jobs) as pool:
        active = {}
        check_quota(a.flow)
        while queue or active:
            while queue and len(active) < a.jobs:
                idx = next((i for i, j in enumerate(queue) if
                            list(active.values()).count(j[1]) < (a.jobs+2)//3), None)
                if idx is None:
                    break
                job = queue.pop(idx)
                active[pool.submit(execute, job)] = job[1]
            done, _ = wait(active, return_when=FIRST_COMPLETED)
            for future in done:
                engine = active.pop(future)
                status = future.result()
                failures[engine] = failures[engine]+1 if status == 'runtime' else 0
                if failures[engine] >= 5:
                    raise RuntimeError(engine+' repeated failures')
            check_quota(a.flow)


if __name__ == '__main__':
    main()
