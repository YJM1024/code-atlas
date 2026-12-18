"""Append-only offline event ledger. All identifiers are opaque.

A priced run pins "price". Each job declares "requests" as an immutable map
from request key to "ok" or "failed". Each request needs one matching charge
with the same outcome, price version and a measured nonnegative micro-amount.
Unmetered exports and old databases remain traceable, with unknown cost.
"""
import hashlib
import json
import re
import sqlite3

PARENT = {'run': None, 'job': 'run', 'evidence': 'job', 'claim': 'evidence', 'verify': 'claim',
          'decision': 'verify', 'approval': 'decision', 'charge': 'job'}
KEYS = {'run', 'id', 'kind', 'parent', 'state', 'revision', 'digest', 'question', 'scene', 'build',
        'repo', 'attempt', 'request', 'requests', 'micros', 'price', 'policy', 'reviewer', 'source', 'entity'}
SCOPE = ('build', 'question', 'scene', 'attempt', 'policy', 'price')


def opaque(value):
    return isinstance(value, str) and re.fullmatch(r'[A-Za-z0-9_.-]{1,128}', value)


def record(run, id, kind, **fields):
    data = dict(run=run, id=id, kind=kind, **fields)
    if set(data) - KEYS or kind not in PARENT or (PARENT[kind] is None) != ('parent' not in data):
        raise ValueError('invalid event')
    for key, v in data.items():
        if key == 'micros':
            if type(v) is not int or v < 0:
                raise ValueError('invalid charge')
        elif key == 'requests':
            if (kind != 'job' or not isinstance(v, dict) or not v or
                    any(not opaque(k) or outcome not in ('ok', 'failed') for k, outcome in v.items())):
                raise ValueError('invalid request manifest')
            data[key] = dict(v)
        elif not opaque(v):
            raise ValueError('expected opaque key')
    if kind == 'charge':
        if not data.get('request') or 'micros' not in data:
            raise ValueError('incomplete charge')
    elif {'micros', 'request'} & data.keys():
        raise ValueError('charge outside request')
    return data


def fingerprint(prev, body):
    return hashlib.sha256((prev + body).encode()).hexdigest()


def encode(event):
    return json.dumps(event, sort_keys=True, separators=(',', ':'))


def permit(run, allowed):
    if allowed(run) is not True:
        raise PermissionError('scope denied')


class _Execution:
    """Replay the same identity and parent checks on append and recovery."""

    def __init__(self):
        self.root = None
        self.events = {}
        self.expected = set()
        self.charges = {}
        self.unmetered = False

    def accept(self, event, restoring=False):
        key, kind = event['id'], event['kind']
        if key in self.events:
            if restoring or self.events[key] != event:
                raise ValueError('conflicting replay')
            return False
        if kind == 'run':
            if self.root is not None:
                raise ValueError('duplicate execution')
            self.root = event
        else:
            parent = self.events.get(event['parent'])
            if not parent or parent['kind'] != PARENT[kind]:
                raise ValueError('missing causal parent')
            if any(k in event and k in self.root and event[k] != self.root[k] for k in SCOPE):
                raise ValueError('execution scope differs')
        if kind == 'job':
            manifest = event.get('requests')
            if manifest is None:
                self.unmetered = True
            else:
                if not self.root.get('price') or self.expected.intersection(manifest):
                    raise ValueError('missing price or reused request declaration')
                self.expected.update(manifest)
        if kind == 'charge':
            request = event['request']
            manifest = parent.get('requests')
            if restoring and manifest is None:
                # Previous versions accepted charges without prior declarations.
                # Keep their provenance but never infer a complete denominator.
                self.unmetered = True
            elif (not manifest or request not in manifest or event.get('state') != manifest[request]
                  or not event.get('price') or event['price'] != self.root.get('price')):
                raise ValueError('undeclared request, outcome or price mismatch')
            previous = self.charges.get(request)
            if previous is not None:
                if dict(previous, id=key) != event:
                    raise ValueError('conflicting request charge')
                if not restoring:
                    return False
                if manifest is not None:
                    raise ValueError('duplicate stored charge')
            self.charges[request] = event
        self.events[key] = event
        return True

    def cost(self):
        if self.unmetered or not self.expected or self.charges.keys() != self.expected:
            return None
        return sum(event['micros'] for event in self.charges.values())


class Ledger:
    def __init__(self, path):
        self.db = sqlite3.connect(path)
        try:
            self.db.execute("""CREATE TABLE IF NOT EXISTS events(
                seq INTEGER PRIMARY KEY, run TEXT NOT NULL, id TEXT NOT NULL,
                body TEXT NOT NULL, digest TEXT NOT NULL, UNIQUE(run,id))""")
            self.audit()
        except BaseException:
            self.close()
            raise

    def close(self):
        self.db.close()

    def _version(self):
        # data_version changes for external commits, total_changes for local
        # mutations. An uncommitted cache is discarded on any failed append.
        return self.db.execute('PRAGMA data_version').fetchone()[0], self.db.total_changes

    def audit(self, expected=None):
        version = self._version()
        last, count, runs = '', 0, {}
        for seq, run, key, body, digest in self.db.execute('SELECT * FROM events ORDER BY seq'):
            count += 1
            if seq != count or fingerprint(last, body) != digest:
                raise ValueError('tampered event')
            try:
                event = record(**json.loads(body))
            except TypeError as exc:
                raise ValueError('malformed event') from exc
            if event['id'] != key or event['run'] != run or encode(event) != body:
                raise ValueError('tampered identity or noncanonical event')
            if run not in runs:
                runs[run] = _Execution()
            runs[run].accept(event, restoring=True)
            last = digest
        if expected is not None and expected != last:
            raise ValueError('ledger head differs from frozen manifest')
        self._runs, self._head, self._checked = runs, last, version
        return count

    def _refresh(self):
        if self._checked != self._version():
            self.audit()

    def head(self):
        self._refresh()
        return self._head

    def append(self, event, allowed):
        event = record(**event)
        run = event['run']
        permit(run, allowed)
        try:
            with self.db:
                self.db.execute('BEGIN IMMEDIATE')
                self._refresh()
                if run not in self._runs:
                    self._runs[run] = _Execution()
                accepted = self._runs[run].accept(event)
                if accepted:
                    body = encode(event)
                    self._head = fingerprint(self._head, body)
                    self.db.execute('INSERT INTO events(run,id,body,digest) VALUES(?,?,?,?)',
                                    (run, event['id'], body, self._head))
                    self._checked = self._version()
                # Check revocation even for an idempotent replay. A denial
                # here rolls back the entire insert before it can be observed.
                permit(run, allowed)
            return accepted
        except BaseException:
            # The transaction also rolls back on interruption, even though
            # SQLite's total_changes still counts the tentative insert.
            self._checked = None
            raise

    def trace(self, run, key, allowed):
        permit(run, allowed)
        self._refresh()
        execution = self._runs.get(run)
        result = []
        while True:
            event = execution.events.get(key) if execution else None
            if not event or len(result) >= len(PARENT):
                raise ValueError('invalid trace')
            result.append(record(**event))
            if event['kind'] == 'run':
                break
            key = event['parent']
        permit(run, allowed)
        return result[::-1]

    def cost(self, run, allowed):
        permit(run, allowed)
        self._refresh()
        execution = self._runs.get(run)
        amount = execution.cost() if execution else None
        permit(run, allowed)
        return amount
