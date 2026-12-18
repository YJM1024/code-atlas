"""Offline check of the published aggregate. Does not certify the semantic judgments."""
import argparse
import csv
import json
from pathlib import Path
import re

from report import TOKENS, rate, summary
from review import MARKS


def verify_export(folder):
    result = json.loads((folder/'scores.json').read_text())
    with (folder/'runs.csv').open(newline='', encoding='utf8') as f:
        rows = list(csv.DictReader(f))
    seen = {}
    for r in rows:
        if not re.fullmatch(r'P(0[1-9]|[1-3][0-9]|40)[ab]', r['task']):
            raise ValueError('invalid task')
        if not r['grades'] or set(r['grades']) - set(MARKS):
            raise ValueError('invalid grades')
        if r['status'] != 'ok' and set(r['grades']) != {'U'}:
            raise ValueError('credit on failure')
        for h in ('recordHash', 'reviewHash'):
            if not re.fullmatch('[a-f0-9]{64}', r[h]):
                raise ValueError('missing hash')
        same = (r['system'], len(r['grades']), r['reviewHash'])
        if same != seen.setdefault(r['task'], same):
            raise ValueError('unpaired judgments')
        for k in ('calls', 'reads', 'observedBytes', 'extra', 'readHits', 'citedHits', 'usageRecords'):
            r[k] = int(r[k])
        r['seconds'] = float(r['seconds'])
        if not (0 <= r['reads'] <= r['calls'] <= 16 and 0 <= r['observedBytes'] <= 48000 and
                r['grades'].count('E') <= r['citedHits'] <= r['readHits'] <= len(r['grades'])):
            raise ValueError('budget or receipt mismatch')
        r['usd'] = float(r['usd']) if r['usd'] else None
        for k in TOKENS:
            r[k] = int(r[k]) if r[k] else None
        if not r['usageRecords']:
            if any(r[k] is not None for k in ('usd', *TOKENS)):
                raise ValueError('unreported usage')
        elif r['usd'] != round(rate(r), 7):
            raise ValueError('cost mismatch')
    if round(rate(result['reviewer']), 7) != result['reviewer']['usd']:
        raise ValueError('review pricing')
    if summary(rows, result['reviewer']) != result:
        raise ValueError('aggregate mismatch')
    print('verified', len(rows), 'runs,', len(seen), 'paired tasks')


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('folder', type=Path)
    verify_export(parser.parse_args().folder)
