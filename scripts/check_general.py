"""Fail on known pilot fingerprints in distribution inputs, with no access to oracles."""
from pathlib import Path
import re
import sys

ROOT = Path(__file__).resolve().parents[1]
# Test-only negative controls. This does not establish freedom from all special cases.
BLOCKED = re.compile(
    r"helidon|sock[ -]?shop|gh/(?:orders|payment|shipping|users|carts)|"
    r"payment(?:limit|grpc|service)|payment\.limit|shiporder|isAuthorised|"
    r"saleor|open-im-server|openim-sdk|acmeair|mojaloop|central-ledger|"
    r"gitlab-shell|gitaly|openstack/|android/bootable|update_engine|"
    r"订单限额|支付限额|支付授权|拒绝的支付|授权记录|配送|"
    r"public-cases\.json|pilot-repos|ATLAS_PILOT_ROOT|/blind/|[a-f0-9]{40}\b", re.I)

def inspect():
    assert BLOCKED.search("PaymentLimit") and BLOCKED.search("gh/orders")
    assert not BLOCKED.search("gitlab.com/some/group")
    count, bad = 0, []
    for path in [ROOT / "web/index.html", *(p for name in ("cmd","internal","web/src","web/public","web/dist")
                                                 for p in (ROOT / name).rglob("*") if p.is_file())]:
        if ("testdata" in path.parts or path.name.endswith(("_test.go",".test.ts",".test.tsx"))
                or path.suffix not in {".go",".ts",".tsx",".js",".json",".html",".svg",".css"}):
            continue
        count += 1
        for i, line in enumerate(path.read_text().splitlines(),1):
            if match := BLOCKED.search(line):
                bad.append((str(path.relative_to(ROOT)), i, match.group()))
    print(f"分发文件 {count}，已知样本标记 {len(bad)}")
    for item in bad:
        print(*item)
    return int(bool(bad) or count == 0)

if __name__ == "__main__":
    sys.exit(inspect())
