import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from agent import METHOD, SCHEMA, TOOL, digest, encoded, normalize, verify, command
from report import adjudicate, aggregate, meter, paired, rate, summary
from review import check_record, checked, candidate, overlap


def answer(refs):
    return dict(findings=[dict(text='The function returns immediately.', refs=refs)],
                external_calls=[], configuration_refs=[], discovered_targets=[], unresolved_items=[])


def source():
    body = b'r1 f.go\n1 package f\n2 const n = 1\n'
    return dict(n=1, action='read', status='truncated', file='f.go', start=1, end=2,
                bytes=len(body), hash=digest(body))


class AgentTests(unittest.TestCase):
    def test_forged_missing_or_empty_reads(self):
        event = source()
        self.assertEqual(verify(answer(['r1']), [event]), {'r1': event})
        for data, events in [
                (answer([]), [event]), (answer(['r1']), []), (answer(['r9']), [event]),
                (answer(['r1']), [dict(event, action='search')]),
                (answer(['r1']), [dict(event, end=0)]),
                (answer(['r1']), [dict(event, status='invalid_read')]),
                (dict(answer(['r1']), extra=1), [event])]:
            with self.assertRaises(ValueError):
                verify(data, events)

    def test_replay_including_hash_and_budget(self):
        request = dict(model='m', maxTools=1, maxBytes=100)
        record = dict(inputHash=digest(encoded(request)), methodHash=digest(encoded([METHOD, TOOL, SCHEMA])),
                      events=[source()], sources={'r1': source()}, status='ok',
                      models=['m'], report=answer(['r1']))
        def lines(file):
            return ['package f', 'const n = 1']
        check_record(record, request, lines)
        for bad in (dict(record, models=['n']), dict(record, sources={}),
                    dict(record, events=[source(), source()]), dict(record, events=[dict(source(), bytes=101)])):
            with self.assertRaises(ValueError):
                check_record(bad, request, lines)
        with self.assertRaises(ValueError):
            check_record(record, request, lambda file: ['package f', 'const n = 3'])

    @patch('agent.shutil.which', side_effect=lambda name: '/usr/bin/'+name)
    def test_isolation(self, which):
        with tempfile.TemporaryDirectory() as d:
            args, env = command('codex', dict(request=dict(model='m', effort='medium')), Path('cfg'),
                                '/bin/raa', Path(d), 'not-for-client')
            self.assertNotIn('OPENAI_API_KEY', env)
            self.assertNotIn('not-for-client', str(args))
            for flag in ('--ephemeral', '--ignore-user-config', 'shell_tool', 'web_search="disabled"',
                         'mcp_servers.atlas.required=true', 'multi_agent', 'read-only'):
                self.assertIn(flag, args)
        with self.assertRaises(ValueError):
            command('native', {}, Path('cfg'), '/bin/raa', Path('empty'), None)

    def test_no_credit_for_search_or_missing_run(self):
        ref = dict(file='f.go', line=3, end=4)
        self.assertIsNone(overlap(source(), ref))
        self.assertIsNone(overlap(source(), dict(ref, line=1, file='other.go')))
        data = candidate(dict(report=answer(['r1']), sources={'r1': source()}), [ref])
        payload = dict(A=data, B=data, C=candidate({}, [ref]), reference=[ref])
        grades = {k: dict(grades=[dict(mark='E', sentences=[] if k == 'C' else [1], reason='')], extra=[])
                  for k in 'ABC'}
        out = checked(payload, grades)
        self.assertEqual([v['grades'][0]['mark'] for v in out.values()], ['S', 'S', 'U'])
        with self.assertRaises(ValueError):
            checked(payload, dict(grades, A=dict(grades=[])))

    def test_accounting(self):
        row = normalize(dict(input_tokens=1000, output_tokens=50, output_tokens_details=dict(reasoning_tokens=20),
                             input_tokens_details=dict(cached_tokens=250, cache_write_tokens=500)))
        self.assertEqual(meter([])['usd'], None)
        self.assertEqual(meter([row])['usd'], .002275)
        flat = normalize(dict(input_tokens=1000, output_tokens=50, cached_input_tokens=250,
                              cache_write_input_tokens=500, reasoning_output_tokens=20))
        self.assertEqual(row, flat)
        self.assertEqual(rate(flat), rate(dict(flat, reasoning=0)))
        with self.assertRaises(ValueError):
            rate(dict(flat, cached=1000))

    def test_review_edits_need_original_digest_and_mark(self):
        edit = dict(before='S', after='E', basis='cited complete method', reviewHash='d')
        self.assertEqual(adjudicate('PS', 'q', 'A', 'd', {('q', 'A', 2): edit}), 'PE')
        for marks, sha in [('PE', 'd'), ('PS', 'changed')]:
            with self.assertRaises(ValueError):
                adjudicate(marks, 'q', 'A', sha, {('q', 'A', 2): edit})

    def test_denominators_and_pairing(self):
        row = dict(task='q1a', system='alpha', grades='EE', extra=0, calls=16, reads=2, readHits=2,
                   citedHits=2, status='ok', seconds=4, **meter([normalize(dict(input_tokens=12, output_tokens=2))]))
        fail = dict(row, task='q1b', grades='U', status='runtime', seconds=10, **meter([]))
        res = aggregate([row, fail])
        self.assertEqual((res['tasks'], res['facts'], res['full'], res['paired'], res['missing']), (2, 3, 1, 0, 1))
        self.assertEqual((res['p95'], res['meanUsd'], res['supported']), (10, None, 66.67))
        with self.assertRaises(ValueError):
            paired([row], [fail])
        with self.assertRaises(ValueError):
            summary([dict(row, engine='sdk')]*240, {})


if __name__ == '__main__':
    unittest.main()
