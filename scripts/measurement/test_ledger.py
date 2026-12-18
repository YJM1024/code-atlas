import hashlib
import json
import sqlite3
import tempfile
import unittest
from pathlib import Path

if __package__:
    from .ledger import Ledger, record
else:
    from ledger import Ledger, record


class LedgerTest(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.path = Path(folder.name) / 'data.sqlite'
        self.ledger = Ledger(self.path)
        self.addCleanup(self.ledger.close)
        self.auth = {'R'}
        self.allow = lambda s: s in self.auth
        self.add('run', 'run', price='v1', build='b1', scene='offline', question='q', attempt='1')

    def add(self, id, kind, **more):
        return self.ledger.append(record('R', id, kind, **more), self.allow)

    def charge(self, id='c', **more):
        fields = dict(parent='j', request='a', micros=7, state='ok', price='v1')
        self.add(id, 'charge', **dict(fields, **more))

    def test_recover_trace_and_review_versions(self):
        self.add('job', 'job', parent='run', revision='commit')
        self.assertFalse(self.add('job', 'job', parent='run', revision='commit'))
        with self.assertRaises(ValueError):
            self.add('job', 'job', parent='run', state='changed')
        self.add('e', 'evidence', parent='job', digest='locked')
        self.add('c', 'claim', parent='e', entity='claim1')
        self.add('check', 'verify', parent='c')
        self.add('review', 'decision', parent='check', revision='v1')
        self.add('rerate', 'decision', parent='check', revision='v2')
        self.add('approval', 'approval', parent='review', state='pending')
        head = self.ledger.head()
        for _ in range(3):
            other = Ledger(self.path)
            try:
                trail = other.trace('R', 'approval', self.allow)
                self.assertEqual([r['id'] for r in trail], ['run', 'job', 'e', 'c', 'check', 'review', 'approval'])
                self.assertEqual(trail[2]['digest'], 'locked')
                self.assertEqual(other.trace('R', 'rerate', self.allow)[-1]['revision'], 'v2')
                self.assertFalse(other.append(trail[-1], self.allow))
                self.assertEqual(other.audit(head), 8)
                self.assertIsNone(other.cost('R', self.allow))
            finally:
                other.close()
        self.auth.clear()
        with self.assertRaises(PermissionError):
            self.ledger.trace('R', 'approval', self.allow)
        with self.assertRaises(PermissionError):
            self.add('request', 'charge', parent='job', request='x', micros=1)

    def test_strict_permission_and_late_revocation(self):
        self.add('j', 'job', parent='run', requests={'a': 'ok'})
        self.charge()
        count, head = self.ledger.audit(), self.ledger.head()
        for op in (
            lambda auth: self.ledger.trace('R', 'c', auth),
            lambda auth: self.ledger.cost('R', auth),
            lambda auth: self.ledger.append(record('R', 'j', 'job', parent='run', requests={'a': 'ok'}), auth),
            lambda auth: self.ledger.append(record('R', 'e', 'evidence', parent='j'), auth),
        ):
            for denied in (False, None, 1, 'denied', 'true', ['R']):
                with self.subTest(value=denied), self.assertRaises(PermissionError):
                    op(lambda _: denied)
                checks = iter((True, denied))
                with self.assertRaises(PermissionError):
                    op(lambda _: next(checks))
                self.assertEqual(self.ledger.head(), head)
                self.assertEqual(self.ledger.audit(head), count)
        with self.assertRaises(ValueError):
            self.ledger.trace('R', 'e', self.allow)

    def test_prices_and_complete_success_failure_records(self):
        self.assertIsNone(self.ledger.cost('R', self.allow))
        manifest = {'a': 'ok', 'b': 'failed'}
        self.add('j', 'job', parent='run', requests=manifest)
        manifest.clear()
        self.charge()
        self.assertIsNone(self.ledger.cost('R', self.allow))
        for change in (dict(state='ok', request='b'), dict(request='missing'), dict(price='old'),
                       dict(request='b', state='failed', micros=-1), dict(micros=True)):
            with self.subTest(change=change), self.assertRaises(ValueError):
                self.charge('bad', **change)
        for absent in ('micros', 'price', 'state'):
            fields = dict(parent='j', request='b', state='failed', price='v1', micros=3)
            fields.pop(absent)
            with self.subTest(absent=absent), self.assertRaises(ValueError):
                self.add('bad', 'charge', **fields)
        self.assertIsNone(self.ledger.cost('R', self.allow))
        self.charge('fail', request='b', state='failed', micros=3)
        self.assertEqual(self.ledger.cost('R', self.allow), 10)
        self.add('retry', 'job', parent='run', requests={'c': 'ok'})
        self.assertIsNone(self.ledger.cost('R', self.allow))
        self.charge('s', parent='retry', request='c', micros=0)
        self.assertEqual(self.ledger.cost('R', self.allow), 10)
        self.add('offline', 'job', parent='run')
        self.assertIsNone(self.ledger.cost('R', self.allow))

    def test_interrupted_insert_is_not_cached_as_paid(self):
        self.add('j', 'job', parent='run', requests={'a': 'ok'})
        old_head = self.ledger.head()
        calls = iter((True, False))

        def interrupted(_):
            if not next(calls):
                raise KeyboardInterrupt
            return True

        event = record('R', 'c', 'charge', parent='j', request='a', state='ok', price='v1', micros=7)
        with self.assertRaises(KeyboardInterrupt):
            self.ledger.append(event, interrupted)
        self.assertIsNone(self.ledger.cost('R', self.allow))
        self.assertEqual(self.ledger.head(), old_head)
        self.assertTrue(self.ledger.append(event, self.allow))
        self.assertEqual(self.ledger.cost('R', self.allow), 7)

    def test_idempotent_across_recovery_and_distinct_executions(self):
        self.add('j', 'job', parent='run', requests={'a': 'ok'})
        self.charge()
        head = self.ledger.head()
        other = Ledger(self.path)
        self.addCleanup(other.close)
        for event_id in ('c', 'other'):
            duplicate = record('R', event_id, 'charge', parent='j', request='a', micros=7, state='ok', price='v1')
            self.assertFalse(other.append(duplicate, self.allow))
        self.assertEqual(other.audit(head), 3)
        with self.assertRaises(ValueError):
            self.charge('conflict', micros=8)
        with self.assertRaises(ValueError):
            self.add('extra', 'job', parent='run', requests={'a': 'failed'})
        self.auth.add('S')
        for event in (record('S', 'run', 'run', price='v2'),
                      record('S', 'j', 'job', parent='run', requests={'a': 'failed'}),
                      record('S', 'c', 'charge', parent='j', request='a', price='v2', state='failed', micros=2)):
            self.assertTrue(other.append(event, self.allow))
        self.assertEqual(self.ledger.cost('S', self.allow), 2)
        self.assertEqual(self.ledger.cost('R', self.allow), 7)
        self.assertEqual(self.ledger.audit(), 6)
        for _ in range(2):
            copy = Ledger(self.path)
            try:
                self.assertEqual(copy.cost('R', self.allow), 7)
                self.assertEqual(copy.cost('S', self.allow), 2)
                trail = copy.trace('R', 'c', self.allow)
                self.assertEqual([e['kind'] for e in trail], ['run', 'job', 'charge'])
                trail[1]['requests'].clear()
                self.assertEqual(copy.trace('R', 'c', self.allow)[1]['requests'], {'a': 'ok'})
            finally:
                copy.close()

    def test_bound_identity_and_invalid_request_manifests(self):
        for kwargs in (dict(parent='unknown'), dict(parent='run', state='/tmp/private'),
                       dict(parent='run', url='sample'), dict(parent='run', build='b2'),
                       dict(parent='run', scene='live'), dict(parent='run', attempt='2'),
                       dict(parent='run', question='other'), dict(parent='run', price='v3')):
            with self.subTest(fields=kwargs), self.assertRaises(ValueError):
                self.add('j', 'job', **kwargs)
        for manifest in ({}, 'abc', {'a': 'pending'}, {'/private': 'ok'}, ['a'], {'a': True}):
            with self.subTest(manifest=manifest), self.assertRaises(ValueError):
                self.add('j', 'job', parent='run', requests=manifest)
        with self.assertRaises(ValueError):
            self.add('e', 'evidence', parent='run')
        self.add('offline', 'job', parent='run')
        with self.assertRaises(ValueError):
            self.charge(parent='offline')
        with self.assertRaises(ValueError):
            self.add('bad', 'charge', parent='offline', request='request', micros=4)
        self.assertIsNone(self.ledger.cost('R', self.allow))

    def inject(self, event):
        # Independent writer using the old SQLite schema and canonical encoding.
        with sqlite3.connect(self.path) as db:
            prev = db.execute('SELECT digest FROM events ORDER BY seq DESC LIMIT 1').fetchone()[0]
            body = json.dumps(event, sort_keys=True, separators=(',', ':'))
            digest = hashlib.sha256((prev + body).encode()).hexdigest()
            db.execute('INSERT INTO events(run,id,body,digest) VALUES(?,?,?,?)',
                       (event['run'], event['id'], body, digest))
        return digest

    def test_old_database_keeps_provenance_without_estimated_cost(self):
        self.auth.add('old')
        self.inject(dict(run='old', id='root', kind='run'))
        self.inject(dict(run='old', id='work', kind='job', parent='root', state='done'))
        for key in ('first', 'duplicate'):
            head = self.inject(dict(run='old', id=key, kind='charge', parent='work', request='same', micros=17))
        for _ in range(2):
            copy = Ledger(self.path)
            try:
                self.assertEqual(copy.audit(head), 5)
                self.assertEqual(copy.trace('old', 'duplicate', self.allow)[-1]['micros'], 17)
                self.assertIsNone(copy.cost('old', self.allow))
                with self.assertRaises(ValueError):
                    copy.append(record('old', 'j', 'job', parent='root', requests={'new': 'ok'}), self.allow)
                with self.assertRaises(ValueError):
                    copy.append(record('old', 'extra', 'charge', parent='work', request='new', micros=6), self.allow)
            finally:
                copy.close()

    def test_tamper_while_open_and_on_recovery(self):
        self.add('j', 'job', parent='run', requests={'a': 'ok'})
        self.charge()
        with sqlite3.connect(self.path) as db:
            db.execute("UPDATE events SET digest='changed' WHERE id='j'")
        for op in (self.ledger.audit, lambda: self.ledger.trace('R', 'j', self.allow),
                   lambda: self.ledger.cost('R', self.allow), lambda: Ledger(self.path),
                   lambda: self.add('e', 'evidence', parent='j')):
            with self.assertRaises(ValueError):
                op()

    def test_recomputed_chain_cannot_bypass_causality(self):
        self.add('j', 'job', parent='run', requests={'a': 'ok'})
        self.charge()
        self.inject(dict(run='R', id='clone', kind='charge', parent='j', request='a',
                         price='v1', micros=7, state='ok'))
        with self.assertRaisesRegex(ValueError, 'duplicate stored charge'):
            self.ledger.audit()
        with self.assertRaises(ValueError):
            Ledger(self.path)

    def test_frozen_head_detects_suffix_removal(self):
        self.add('j', 'job', parent='run', requests={'a': 'ok'})
        self.charge()
        head = self.ledger.head()
        with self.ledger.db:
            self.ledger.db.execute("DELETE FROM events WHERE id='c'")
        self.assertIsNone(self.ledger.cost('R', self.allow))
        with self.assertRaisesRegex(ValueError, 'frozen manifest'):
            self.ledger.audit(head)


if __name__ == '__main__':
    unittest.main()
