"""Use sealed public rows to test the real shape, never manufacture a passing review."""
import json
import shutil
import tempfile
from pathlib import Path
import unittest

from export import CHANGE, read, write
from summary import recount
from gates import admission,assess,ORDER

SOURCE=CHANGE/'r1/runs/rc1/raw'


class DecisionReview(unittest.TestCase):
    def setUp(self):
        directory=tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.root=Path(directory.name)
        for k in ('cases','exact','wide','probes','events'):
            shutil.copy(SOURCE/(k+'.json'),self.root)

    def test_offline_round_trip(self):
        summary,view=recount(self.root)
        self.assertEqual(json.loads(json.dumps(view)),view)
        self.assertEqual(len(view['rows']),80)
        self.assertEqual(summary['production'],dict(N0='unmeasured',**{'M06.3':'unmeasured'}))

    def test_reject_mixed_case_evidence(self):
        for file,mutate in [
            ('cases',lambda d:d['P01'].update(agreement=False,decision='pending')),
            ('cases',lambda d:d['P01'].update(log='',reads=0)),
            ('cases',lambda d:d['P01']['reviews'][1].update(actor=d['P01']['reader'])),
            ('wide',lambda d:[r.update(build='stale') for r in d['index'].values()]),
            ('wide',lambda d:d['after']['P01'].update(missing=-1,blocked=-2)),
            ('wide',lambda d:d['after']['P01'].update(seconds=-1)),
            ('exact',lambda d:d['scheduler'].pop('P24')),
            ('exact',lambda d:d['after']['P01'].update(input='other')),
            ('probes',lambda d:d.update(source='unmeasured')),
            ('probes',lambda d:d.update(build='other')),
            ('events',lambda d:d.update(rows=0)),
        ]:
            with self.subTest(file=file):
                path=self.root/(file+'.json')
                data=read(SOURCE/path.name)
                mutate(data)
                write(path,data)
                with self.assertRaises(ValueError):
                    recount(self.root)
                shutil.copy(SOURCE/path.name,path)

    def test_admission_requires_independent_series(self):
        import atlas_metrics
        history=[dict(stage=s,author='author',reviewer='reviewer',build='v1',positive=True,negative=True,
                      log='a'*64,primary='pass',guards=dict.fromkeys(('M12.1','M12.2','M12.3','M12.4'),'pass')) for s in ORDER]
        decisions=[dict(build='v1',receipt=x*64,reviewer=x,decision='approved') for x in 'bc']
        metrics=dict.fromkeys(atlas_metrics.contracts(),'pass')
        metrics.update(N0='observe',build='v1',source='independent-live')
        state=assess(history)
        self.assertTrue(admission(state,metrics,*decisions)['release'])
        for changes in [dict(source='offline'),dict(build='old'),dict(N0='unmeasured'),{'M06.3':'unmeasured'}]:
            self.assertFalse(admission(state,dict(metrics,**changes),*decisions)['release'])
        with self.assertRaises(ValueError):
            assess([dict(history[0],build=None)])
