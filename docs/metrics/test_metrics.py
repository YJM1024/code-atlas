import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import atlas_metrics as metrics


class RegistryTest(unittest.TestCase):
    def test_dictionary_and_baseline(self):
        self.assertEqual(metrics.check(), 38)

    def test_wrong_source(self):
        self.assertEqual(metrics.evaluate('N0', 40, 40, source='read'), 'unmeasured')
        self.assertEqual(metrics.evaluate('M07.1', 131, 131, source='read'), 'unmeasured')

    def test_exact_targets(self):
        self.assertEqual(metrics.evaluate('M06.1', 36, 40, source='dispatch'), 'fail')
        self.assertEqual(metrics.evaluate('M06.1', 97, 100, source='dispatch'), 'pass')
        self.assertEqual(metrics.evaluate('M05.4', 0.15, 3, source='usage'), 'pass')
        self.assertEqual(metrics.evaluate('M05.4', 0.151, 3, source='usage'), 'fail')
        self.assertEqual(metrics.evaluate('M05.4', None, 3, source='usage'), 'unmeasured')
        self.assertEqual(metrics.evaluate('M05.4', 0, 0, source='usage'), 'inapplicable')
        self.assertEqual(metrics.evaluate('M12.4', 0, source='usage'), 'pass')

    def test_bad_card(self):
        original = (metrics.HERE / 'README.md').read_text()
        first = next(line for line in original.splitlines() if line.startswith('|M01.1'))
        for body in (original + first + '\n', original.replace('|checkout|', '| |'),
                     original.replace('|Q10|', '|Q01|'), original.replace('|Q08|', '|Q01|')):
            with tempfile.TemporaryDirectory() as folder, patch.object(metrics, 'HERE', Path(folder)):
                (Path(folder) / 'README.md').write_text(body)
                with self.assertRaises(ValueError):
                    metrics.registry()

    def test_bindings(self):
        with tempfile.TemporaryDirectory() as folder:
            p = Path(folder)
            (p/'plan.json').write_text('{"tasks":[{"id":"task"}]}')
            row = dict(primary=['N0'], guard=['M12.1'], baseline='r1', target='observation')
            for rows in ({}, {'task':dict(row, guard=['M99.1'])},
                         {'task':dict(row, primary='N0')}, {'task':dict(row, target=' ')}):
                (p/'metrics.json').write_text(json.dumps(dict(version='1.0', tasks=rows)))
                with self.assertRaises(ValueError):
                    metrics.check(p)
