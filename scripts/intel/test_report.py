from pathlib import Path
import shutil
import tempfile
import unittest

from report import audit, PUBLIC


class ReplayAudit(unittest.TestCase):
    def test_no_release_by_location(self):
        summary = audit(PUBLIC)
        self.assertFalse(summary['replayGate']['eligible'])
        self.assertEqual(summary['replayGate']['metrics']['N0'], 'unmeasured')
        self.assertEqual(summary['replayGate']['metrics']['M06.1'], 'fail')

    def test_lost_duplicate_or_relabelled(self):
        with tempfile.TemporaryDirectory() as folder:
            p = Path(folder)
            for name in ('freeze.json','sample.csv','pairs.csv'):
                shutil.copy(PUBLIC/name, p/name)
            f = p/'pairs.csv'
            lines = f.read_text().splitlines()
            for invalid in (lines[:-1], lines[:-1]+[lines[-2]],
                            [row.replace(',unavailable,', ',candidate,') for row in lines]):
                f.write_text('\n'.join(invalid)+'\n')
                with self.assertRaises(ValueError):
                    audit(p)
