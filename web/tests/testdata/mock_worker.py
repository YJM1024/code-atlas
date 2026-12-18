"""Offline JSONL fixture: no SDK, network, credential access, or model."""
import json
import sys
import time


def exchange(**message):
    print(json.dumps(message), flush=True)
    return json.loads(sys.stdin.readline())


json.loads(sys.stdin.readline())
exchange(kind="permit")
exchange(kind="usage", model="gpt-6.2-sol", usage={"input": 200, "output": 130})
exchange(kind="tool", tool={"action": "read", "file": "routes.py", "start": 1, "end": 14})
# Leave the progress record observable over the normal state poll.
time.sleep(7)
print(json.dumps({"kind": "answer", "answer": {
    "findings": [{"text": "测试判断：负数索引进入异常分支", "refs": ["r1"]}],
    "externalCalls": [], "configurationRefs": [], "discoveredTargets": [],
    "unresolvedItems": [],
}}), flush=True)
