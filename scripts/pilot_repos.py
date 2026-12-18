"""Collect public, shallow Git mirrors. Existing mirrors retain the original HEAD."""
import concurrent.futures
import json
import os
from pathlib import Path
import subprocess

ROOT = Path("/private/tmp/atlas-pro-01/pilots")
# The literal lock is the source of truth, including after a branch moves.
LOCK = {
    "helidon": [
        ("https://github.com/helidon-sockshop/carts", "313b94aec6c6a5cf955208b3b810a911ad2764e6", "2021-07-06T15:48:35-07:00"),
        ("https://github.com/helidon-sockshop/orders", "000a6c13458dc299b591c4a132b5414e11c4143b", "2021-07-02T13:20:59-07:00"),
        ("https://github.com/helidon-sockshop/payment", "20c886ce611f937bdb608885eb238f8e76a14143", "2021-07-02T13:20:59-07:00"),
        ("https://github.com/helidon-sockshop/shipping", "7a2e1b8330c374f9b59b9cceb020f9e018c33342", "2021-07-02T13:20:59-07:00"),
        ("https://github.com/helidon-sockshop/users", "64ec6f0af6e9269e7cc55b284a906d80555b61be", "2021-07-02T13:20:59-07:00"),
    ],
    "saleor": [
        ("https://github.com/saleor/saleor", "b53cd6818e1bfa31037f27285a248bd89aa1dd06", "2026-12-15T12:49:50+01:00"),
        ("https://github.com/saleor/storefront", "e6d340a5173a0bad79f5105698b6d22a0fa96feb", "2026-12-16T12:56:59+01:00"),
    ],
    "openim": [
        ("https://github.com/openimsdk/chat", "73e7b82a64fdc997a415f3a55f697e0c5800f1d1", "2026-07-22T07:46:51+00:00"),
        ("https://github.com/openimsdk/open-im-server", "a101d85ec16cc21bec60005169725adc1ae5649a", "2026-11-10T08:35:07+00:00"),
        ("https://github.com/openimsdk/openim-sdk-core", "5c9670c7fe9a2d5993f5ef6964852d391470f40f", "2026-11-17T07:48:21+00:00"),
    ],
    "acmeair": [
        ("https://github.com/blueperf/acmeair-bookingservice-java", "434163e5c73472e5d58de75ee5dd8f7840711953", "2025-11-24T11:25:54-06:00"),
        ("https://github.com/blueperf/acmeair-customerservice-java", "f5a94530e6109743b72fb77546b14847bc4e227d", "2025-11-24T11:25:18-06:00"),
        ("https://github.com/blueperf/acmeair-flightservice-java", "42f7d75d499b7812bbecbdb1d1f044e92ce34174", "2025-11-24T11:24:10-06:00"),
    ],
    "mojaloop": [
        ("https://github.com/mojaloop/central-ledger", "b8afdf9df18a392280f014247b26377fccd819c9", "2026-12-16T20:44:26+00:00"),
        ("https://github.com/mojaloop/ml-api-adapter", "2c570d7dc898235ffa77760f7bad1dd21a485d35", "2026-12-02T11:03:03+00:00"),
    ],
    "gitlab": [
        ("https://gitlab.com/gitlab-org/gitaly", "7e0e2bc7c77571b9d950d3c146cbdbfd056e0d8b", "2026-12-16T17:18:58-05:00"),
        ("https://gitlab.com/gitlab-org/gitlab-shell", "de00bfb36ee2f2c23683ee609a3515bc108f37b4", "2026-12-16T21:46:19+00:00"),
    ],
    "openstack": [
        ("https://opendev.org/openstack/cinder", "d72d4401891a8610653a46332ab7a58848f8b928", "2026-12-17T07:57:21+00:00"),
        ("https://opendev.org/openstack/nova", "9c79ecae6f95b19d4bfda9551aea5800f2455ae1", "2026-12-14T22:56:35+01:00"),
    ],
    "aosp": [
        ("https://android.googlesource.com/platform/bootable/recovery", "9565b5ee790a4ae7acd0c6c04a2b3e0c7eeced3c", "2025-03-10T12:27:29-07:00"),
        ("https://android.googlesource.com/platform/system/update_engine", "dc84c2552b2d4cf00d2a843cb1c091d99d0499f1", "2025-03-12T17:08:11-07:00"),
    ],
}


def git(*args):
    env = dict(PATH=os.environ["PATH"], GIT_CONFIG_GLOBAL="/dev/null", GIT_CONFIG_NOSYSTEM="1",
               GIT_TERMINAL_PROMPT="0", LC_ALL="C")
    return subprocess.check_output(["git", "-c", "core.hooksPath=/dev/null", "-c", "credential.helper=",
                                    "-c", "http.followRedirects=false", "-c", "http.version=HTTP/1.1", *args], env=env, text=True, timeout=300).strip()


def collect(group, url, sha, date):
    directory = ROOT / url.removeprefix("https://")
    owner, leaf = url.removeprefix("https://").split("/", 1)[1].rsplit("/", 1)
    endpoint = url + (".git" if url.startswith(("https://github.com/", "https://gitlab.com/")) else "")
    if not directory.exists():
        directory.parent.mkdir(parents=True, exist_ok=True)
        git("init", "--quiet", "--bare", "--template=", directory)
        git("-C", directory, "remote", "add", "origin", endpoint)
    if git("-C", directory, "remote", "get-url", "origin").removesuffix(".git") != url:
        raise ValueError("origin mismatch")
    try:
        git("-C", directory, "cat-file", "-e", sha)
    except subprocess.CalledProcessError:
        git("-C", directory, "fetch", "-q", "--depth=1", "--no-tags", "--no-recurse-submodules", endpoint, sha)
        git("-C", directory, "update-ref", "refs/heads/pilot", sha)
        git("-C", directory, "symbolic-ref", "HEAD", "refs/heads/pilot")
    if git("-C", directory, "show", "-s", "--format=%H %cI", sha) != f"{sha} {date}":
        raise ValueError("lock mismatch")
    return dict(id=group + "/" + leaf, url=url, owner=owner,
                ref=sha, commit=sha, time=date, dir=str(directory))


def main():
    index = {key: [] for key in LOCK}
    failed = []
    with concurrent.futures.ThreadPoolExecutor(5) as pool:
        jobs = {pool.submit(collect, group, *row): (group, row[0])
                for group, rows in LOCK.items() for row in rows}
        for job in concurrent.futures.as_completed(jobs):
            group, name = jobs[job]
            try:
                row = job.result()
            except Exception as err:
                print(group, name, err, flush=True)
                failed.append(name)
                continue
            print(row["id"], row["commit"], flush=True)
            index[group].append(row)
            index[group].sort(key=lambda r: r["id"])
    if failed:
        raise SystemExit("Unavailable: " + ", ".join(failed))
    temp = ROOT / "index.tmp"
    temp.write_text(json.dumps(index, indent=2) + "\n")
    temp.replace(ROOT / "index.json")


if __name__ == "__main__":
    main()
