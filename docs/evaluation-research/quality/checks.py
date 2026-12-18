"""Arithmetic and contract checks for the study. No product imports or network."""
import json, math, re, csv
from pathlib import Path
from collections import Counter
from statistics import mean
from replay import compute, require, ROOT, SDK

def check():
    stats=compute()
    r=stats['m36']
    require([r[x]['candidate'] for x in ('before','rc1')]==[30,37],'M36 portfolio')
    require([r[x]['withPeer'] for x in ('before','rc1')]==[28,35],'M36 intersections')
    require([r[x]['full'] for x in ('before','rc1')]==[28,35],'M36 reads')
    require(r['flaggedCandidates']==28 and r['missingStrata']['00']==dict(n=31,before=30,after=31),'M36 missing strata')
    require([r['rc1']['candidate']-(r['before']['candidate']+r['before']['missing']),
             r['rc1']['candidate']+r['rc1']['missing']-r['before']['candidate']]==[-2,10],'M36 missing bounds')
    require(round(100*stats['workflow']['failedUSD']/stats['workflow']['knownUSD'],2)==18.44,'failure cost')
    require(round(100*stats['workflow']['candidate']/40,1)==80,'candidate share')
    require(math.isclose((36/40)*(31/36)+(4/40)*(1/4),32/40),'total probability')
    require(math.isclose((7/math.log2(3)+3/math.log2(5))/(7+3/math.log2(3)+.5),.6077574819,abs_tol=1e-9),'nDCG')
    require(round((1-(math.comb(2,2)/math.comb(4,2)))*100,2)==83.33 and round(100*math.comb(2,2)/math.comb(4,2),2)==16.67,'pass@k / pass^k')
    require(math.isclose(mean([(.8-1)**2,.3**2]),.065),'Brier')
    require(math.isclose((.8-.5)/(1-.5),.6),'kappa')
    require(round(2*sum(math.comb(16,i) for i in range(5))/2**16,4)==.0768,'McNemar')
    require(stats['examples']['trialsForOnePct']==299 and stats['examples']['zeroFailuresUpperPct']==7.216,'zero failure')
    require(math.isclose(.5*(.9-.1)+.5*(.6+.1),.75),'stratified calibration')
    require([a for a in [-1,0,1,50,50.5,51,80,100,101] if (0<a<=100) and not 0<a<=50]==[50.5,51,80,100],'limit')
    require(math.ceil(.97*40)==39 and math.ceil(.97*131)==128,'rounding up')
    require(1+(19-18)/(19-18)*(3-1)==3 and stats['examples']['conditionalP95']==1.1,'P95')
    require(stats['examples']['qualityParity']==1500 and stats['examples']['indexParity']==1000,'indifference')
    examples=0
    cards=[]
    for p in sorted((ROOT/'metrics').glob('*.md')):
        for line in p.read_text().splitlines():
            cells=[x.strip().strip('*') for x in line.strip('|').split('|')]
            if not re.fullmatch('[CTAS][0-9]{2}',cells[0]):continue
            require(len(cells)>=4 and all(cells),'empty metric '+str(cells))
            cards.append(cells[0])
            for a,b,c in re.findall(r'(?<![.\d/×−+\-])(\d+(?:\.\d+)?)\s*/\s*(\d+(?:\.\d+)?)\s*[=＝≈]\s*(\d+(?:\.\d+)?)%',line):
                require(float(b)>0 and abs(100*float(a)/float(b)-float(c))<.051,'ratio '+cells[0])
                examples+=1
    require(len(cards)==len(set(cards))==200,'200 cards')
    require(set(cards)=={prefix+f'{i:02d}' for prefix,n in {'C':54,'A':54,'S':32,'T':60}.items() for i in range(1,n+1)},'cards')
    catalog={}
    for folder,kind,sets in [('papers','L',dict(C=30,A=39,S=11,T=24)),('projects','P',dict(C=18,A=20,S=11,T=8)),('benchmarks','B',dict(C=25,A=29,S=8)),('frameworks','F',dict(T=27,S=13))]:
        ids={x for p in (ROOT/folder).glob('*.md') for x in re.findall(r'\b[ACST]'+kind+r'\d{2}\b',p.read_text())}
        require(ids=={prefix+kind+f'{i:02d}' for prefix,n in sets.items() for i in range(1,n+1)},folder+' missing IDs')
        catalog[folder]=len(ids)
    refs=(ROOT/'atlas/review.md').read_text()
    local=set(re.findall(r'^\|(M\d+\.\d+)\|',(ROOT.parent/'metrics/README.md').read_text(),re.M))
    require(len(local)==37 and local<=set(re.findall(r'M\d+\.\d+',refs)) and '|N0|' in refs,'V1 mapping')
    return {'catalog':catalog, 'cards':len(cards),'literal_ratios_checked':examples,'V1_ids':len(local)+1}
if __name__=='__main__':print(json.dumps(check(),ensure_ascii=False))
