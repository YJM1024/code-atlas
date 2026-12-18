import unittest
from benchmark import cohort, evaluate, pair, adjudicate, totals


class Protocol(unittest.TestCase):
    def setUp(self):
        self.cases=[dict(id=k, family=k, split='regression', revision='r1', required=1) for k in 'abc']
        self.obs=dict(id='a', revision='r1', attempt=1, state='ok', evidence=['ref'], author='reader')
        self.mark=dict(attempt=1,evidence=['ref'],revision='r1',grades='E', extra=[], reviewer='first', reason='source', relation='proved')
        self.votes=[self.mark,dict(self.mark,reviewer='second')]

    def test_missing(self):
        self.assertEqual(len(evaluate(self.cases,[],{})),3)
        self.assertEqual(totals(evaluate(self.cases,[],{}))['n0'],None)
        result=evaluate(self.cases,[self.obs,dict(self.obs,id='b',state='timeout')],{'a':self.votes})
        self.assertEqual(totals(result)['bounds'],[1,2,3])
        self.assertEqual(totals(result)['coverage'],[2,3])
        self.assertEqual(result['c']['state'],'missing')
        self.assertEqual(evaluate(self.cases,[self.obs],{'a':[]})['a']['decision'],'pending')

    def test_contamination(self):
        for row in [dict(self.cases[1],family='a',split='holdout'),dict(self.cases[1],split='holdout',exposed=True)]:
            with self.assertRaises(ValueError):
                cohort([self.cases[0],row])
        for row in [dict(self.obs,id='missing'),dict(self.obs,revision='r2'),self.obs,dict(self.obs,id='b',evidence=[])]:
            with self.assertRaises(ValueError):
                evaluate(self.cases,[self.obs,row],{})
        for mark in [dict(self.mark,reviewer='third',revision='r0'),dict(self.mark,reviewer='reader'),self.mark,dict(self.mark,grades='EE',reviewer='v')]:
            with self.assertRaises(ValueError):
                evaluate(self.cases,[self.obs],{'a':[self.mark,mark]})

    def test_pending_arbitration(self):
        self.votes[1]['grades']='X'
        self.assertEqual(adjudicate(self.votes,1,'reader')['decision'],'pending')
        self.votes.append(dict(self.mark,reviewer='third',role='arbiter'))
        self.assertEqual(adjudicate(self.votes,1,'reader')['decision'],'pass')
        self.votes[2]['reason']=''
        with self.assertRaises(ValueError):
            adjudicate(self.votes,1,'reader')

    def test_paired(self):
        rows={i:dict(family=i,input=i,started=(i=='b')) for i in 'abc'}
        other={i:dict(v,started=(i=='a')) for i,v in rows.items()}
        p=pair(rows,other,'started')
        self.assertEqual((p['gained'],p['lost'],p['priorWins']),(['a'],['b'],1))
        other['c']['input']='changed'
        with self.assertRaises(ValueError):
            pair(rows,other,'started')
