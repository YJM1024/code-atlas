import json
import math
from pathlib import Path
import shutil
import tempfile
import unittest

import atlas_metrics as m


class Contracts(unittest.TestCase):
    def test_replay(self):
        trials = json.loads((m.HERE.parent / 'evaluation-research/quality/observation.json').read_bytes())['trials']
        results = [m.evaluate(t['metric'], t['numerator'], t['denominator'], source=t['source']) for t in trials]
        self.assertEqual(results, ['unmeasured'] * 3 + ['reject','unmeasured','inapplicable','unmeasured'])

    def test_types(self):
        self.assertEqual(len(m.contracts()), 38)
        self.assertEqual(m.evaluate('M06.1',97*10**28,10**30+1,source='dispatch'),'fail')
        for key, row in m.contracts().items():
            with self.subTest(key=key):
                self.assertTrue(all(row.values()))
                opts = {'source':row['source']}
                for value in (False, -1, math.nan, math.inf, '0'):
                    with self.assertRaises(ValueError):
                        m.evaluate(key, value, 1, **opts)
                if row['kind'] in ('mean','ratio'):
                    self.assertNotEqual(m.evaluate(key, 0, **opts), 'pass')
                if row['kind'] == 'ratio':
                    self.assertEqual(m.evaluate(key, 1, 0, **opts), 'reject')
                    with self.assertRaises(ValueError):
                        m.evaluate(key, .5, 1, **opts)
        self.assertEqual(m.score('M10.2',list(range(20)),source='refresh')['value'],18)
        self.assertEqual(m.evaluate('M10.2',[],source='refresh'),'inapplicable')
        self.assertEqual(m.evaluate('M05.3',1,0,source='finish'),'reject')
        self.assertEqual(m.evaluate('M05.3',0,0,source='finish'),'inapplicable')
        with self.assertRaises(ValueError):
            m.evaluate('M05.4',0,1.2,source='usage')
        with self.assertRaises(ValueError):
            m.evaluate('M12.1',0,5,source='access')

    def test_substitutions(self):
        for name in ('CA-INTEL-01','CA-LOOP-01'):
            plan=m.CHANGES/name/'r1'
            self.assertEqual(m.check(plan),38)
            for field,value in [('primary',['M05.3']),('guard',[]),('target','other')]:
                with tempfile.TemporaryDirectory() as folder:
                    tmp=Path(folder)
                    shutil.copy(plan/'plan.json',tmp/'plan.json')
                    rows=json.loads((plan/'metrics.json').read_bytes())
                    rows['tasks']['E03' if 'E03' in rows['tasks'] else 'P1'][field]=value
                    (tmp/'metrics.json').write_text(json.dumps(rows))
                    with self.assertRaises(ValueError):
                        m.check(tmp)
