import unittest
from gates import assess, admission


def decision(stage,build='B',**overrides):
    data=dict(stage=stage,build=build,author='developer',reviewer='other',primary='pass',
              positive=True,negative=True,guards=dict.fromkeys(['M12.1','M12.2','M12.3','M12.4'],'pass'),log='1'*64)
    data.update(overrides)
    return data


class ReviewCycle(unittest.TestCase):
    def test_rework(self):
        rows=[decision(f'P{i}') for i in range(8)]
        self.assertEqual(assess(rows)['next'],None)
        # A counterexample after global review invalidates all dependent stages.
        rows.append(decision('P2',negative=False))
        self.assertEqual(assess(rows)['next'],'P2')
        self.assertEqual(assess(rows)['invalidated'],['P2','P3','P4','P5','P6','P7'])
        with self.assertRaises(ValueError):
            assess(rows+[decision('P7')])
        rows.extend(decision(f'P{i}') for i in range(2,8))
        self.assertIsNone(assess(rows)['next'])
        self.assertEqual(assess(rows+[decision('P0',build='C')])['next'],'P1')
        with self.assertRaises(ValueError):
            assess(rows+[decision('P7',build='C')])

    def test_fail_closed(self):
        for change in [dict(primary='unmeasured'),dict(guards={}),dict(guards={'a':'observe'}),
                       dict(negative=False),dict(log=''),dict(reviewer='developer')]:
            self.assertEqual(assess([decision('P0',**change)])['next'],'P0')
        ok=assess([decision(f'P{i}') for i in range(8)])
        self.assertFalse(admission(ok,{'N0':'pass'},None,None)['release'])
        self.assertFalse(admission(ok,{'N0':'unmeasured'},'a','b')['release'])
        self.assertFalse(admission(ok,{'N0':'pass'},'a','a')['release'])
