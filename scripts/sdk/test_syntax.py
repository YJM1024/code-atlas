import unittest
from syntax import symbols


class TreeQueries(unittest.TestCase):
    def test_nine_languages(self):
        snippets = {
            'py': 'def run(n):\n    return apply(n)',
            'go': 'package x\nfunc run(n int) int { return apply(n) }',
            'rb': 'def run(n)\n return apply(n)\nend',
            'c': 'int run(int n){return apply(n);}',
            'cpp': 'int run(int n){return apply(n);}',
            'java': 'class X{ int run(int n){ return apply(n); }}',
            'ts': 'function run(n:number){return apply(n)}',
            'js': 'function run(n){return apply(n)}',
            'rs': 'fn run(n: i32)->i32{ return apply(n); }',
        }
        for ext, code in snippets.items():
            with self.subTest(ext=ext):
                groups = {(kind, label) for lo, hi, kind, label in symbols('file.'+ext, code)}
                self.assertIn(('def','run'), groups)
                self.assertIn(('call','apply'), groups)
                self.assertIn(('return',''), groups)

    def test_comments_and_strings_are_not_calls(self):
        rows = symbols('file.ts','// fictitious()\nfunction example() { return "ghost()"; }\n')
        self.assertFalse(any(r[2] == 'call' for r in rows))
        self.assertEqual(symbols('file.unknown', 'fn ignore()'), [])


if __name__ == '__main__':
    unittest.main()
