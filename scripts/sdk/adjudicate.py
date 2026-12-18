"""Apply separately recorded, hash-bound public citation reviews without changing initial ratings."""
from pathlib import Path
import argparse
import csv
import json
from verify_export import adjudicated


def main():
    p=argparse.ArgumentParser()
    p.add_argument('folder',type=Path)
    root=p.parse_args().folder
    rows, result = adjudicated(root)
    with (root/'public.csv').open('x',newline='') as f:
        writer=csv.DictWriter(f, fieldnames=list(rows[0]), lineterminator='\n')
        writer.writeheader()
        writer.writerows(rows)
    with (root/'public.json').open('x') as f:
        json.dump(result,f,indent=2)
        f.write('\n')


if __name__=='__main__':
    main()
