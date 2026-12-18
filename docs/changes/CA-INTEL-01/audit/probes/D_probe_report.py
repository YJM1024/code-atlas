from pathlib import Path
import json, sys, tempfile
sys.path.insert(0,str(Path("scripts/intel").resolve()))
import report as r
with tempfile.TemporaryDirectory(dir=Path(__file__).parent) as tmp:
 out=Path(tmp)
 pairs=[dict.fromkeys(r.FIELDS+["missing","blocked","indexes"],0) | dict(task=task,side=side,system="one",status="candidate",jobs=1,hit=1,needed=1,receiptCount=0,candidate=1,peerCompleted=1,peerScheduled=1,gaps=1,seconds=0,digest="") for task in sorted(r.TASKS) for side in ["before","rc1"]]
 sample=[dict(task=task,previous="E",simulated="E",calls=0,bytes=0,refs=0,claims=0,extra=0,digest="") for task in sorted(r.SAMPLE)]
 freeze=dict.fromkeys(["before","rc1"],dict(tasks="",driver="",blockers={}))
 (out/"freeze.json").write_text(json.dumps(freeze))
 r.write(out/"pairs.csv",pairs);r.write(out/"sample.csv",sample)
 result=r.audit(out)
 print("40 repeated single-system rows per side, no hashes, one job with peer completed, no receipts, all hit. Sample has 0 claims, 0 refs")
 print(json.dumps(dict(full=result["rc1"]["full"],peer=result["replayGate"]["metrics"]["M06.1"],eligibility=result["replayGate"]["eligible"],N0=result["replayGate"]["metrics"]["N0"],sample=result["sample"]),ensure_ascii=False))
with tempfile.TemporaryDirectory(dir=Path(__file__).parent) as tmp:
 out=Path(tmp)
 (out/"judge").mkdir()
 tasks={k:{"request":{"commit":"fixed","maxTools":32,"maxBytes":80000}} for k in r.SAMPLE}
 old={k:{"grades":"E"} for k in r.SAMPLE}
 (out/"cross.json").write_text(json.dumps({k:{"grades":"E","extra":[]} for k in r.SAMPLE}))
 (out/"judge"/"answers.json").write_text(json.dumps([dict(task=k,calls=0,bytes=0,claims=[]) for k in r.SAMPLE]))
 for k in r.SAMPLE:
  (out/"judge"/(k[1:]+".jsonl")).write_text("")
 result=list(r.simulation(out,tasks,old))
 print("simulation accepted",len(result),"records with no observations/claims/refs and E label")
