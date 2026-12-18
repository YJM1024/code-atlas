# 八系统公开仓库锁定清单

本次使用 21 个公开 Git 仓库。Helidon 五仓从已有本机镜像复制，其余仓库取自官方托管站点的浅克隆。清单按各自提交锁定，提交时间取 Git committer time，各仓没有共同发布版本的假设。保留完整提交树，未裁剪源码。离线导出后通过 Git blob 校验的普通文件共 21184 个，另跳过 12 个软链接或子模块。历史深度有限，未下载的历史提交无法在离线模式自动补齐。

## 复现

在项目根目录执行以下命令。采集脚本以固定 SHA 为准，缺仓或缺对象时需要公网只读访问。清单只在所有版本和提交时间均匹配后原子替换。资源适配器使用裸仓按提交导出，分析结束释放临时目录。

```sh
python3 -B scripts/pilot_repos.py
export ATLAS_PILOT_ROOT=/private/tmp/atlas-pro-01/pilots
export ATLAS_MIRRORS="$ATLAS_PILOT_ROOT"
go test -count=1 -v ./internal/resource -run '^TestPilotManifest$'
ATLAS_PUBLIC_FETCH_TEST=1 go test -count=1 -v ./internal/resource -run '^TestPublicFetch$'
```

镜像目录规则为 `$ATLAS_MIRRORS/<主机>/<完整命名空间>/<仓库名>`，例如 `gitlab.com/gitlab-org/gitlab-shell`。GitHub 兼容旧版命名空间目录和扁平目录，每次检查 origin。索引 `$ATLAS_MIRRORS/index.json` 按系统分组，dir 是裸仓位置，ref 与 commit 均为下表固定 SHA。当前索引 SHA-256 为 `56ee21db8bad632fd17b23f6ad5d65b633cd1d4b0ab84935e3130c4f4d631aeb`。

## 实测边界

- TestPilotManifest 经正式 Acquire、Verify、Release 逐仓验证下表所有版本。TestPublicFetch 以空缓存在线抽测 users、gitlab-shell、nova、update_engine，四仓均成功。该测试主动关闭离线镜像。
- TestHostIsolation 用四个同名夹具验证来源隔离和 Git 子进程环境。TestPublicHosts 覆盖非法地址及源码链接的生成，未逐页验证远端浏览器渲染。
- TestInventoryPageAndChanges 用 1,001 条本地目录记录验证分页前过滤及未变化提交的快速比较，仅末行有可用镜像。此项不等价于千仓同时克隆。TestSearchRevocation 覆盖读文件后撤权。移动分支、历史重试及变更检查见 TestLockReadRelease。
- 在线仅允许四方公共 HTTPS，禁止跳转、交互认证、外部凭据助手及用户 Git 配置。镜像由本机操作员管理。单仓上限 50,000 条、256 MiB，单文件 16 MiB。固定提交被远端移除且本地无对象时返回不可用，不回退到新分支头。

## 仓库与提交

| ID | 命名空间 | URL | SHA | 提交时间 | 普通文件 | 跳过 |
|---|---|---|---|---|---:|---:|
| helidon/carts | helidon-sockshop | https://github.com/helidon-sockshop/carts | `313b94aec6c6a5cf955208b3b810a911ad2764e6` | 2021-07-06T15:48:35-07:00 | 75 | 0 |
| helidon/orders | helidon-sockshop | https://github.com/helidon-sockshop/orders | `000a6c13458dc299b591c4a132b5414e11c4143b` | 2021-07-02T13:20:59-07:00 | 90 | 0 |
| helidon/payment | helidon-sockshop | https://github.com/helidon-sockshop/payment | `20c886ce611f937bdb608885eb238f8e76a14143` | 2021-07-02T13:20:59-07:00 | 77 | 0 |
| helidon/shipping | helidon-sockshop | https://github.com/helidon-sockshop/shipping | `7a2e1b8330c374f9b59b9cceb020f9e018c33342` | 2021-07-02T13:20:59-07:00 | 69 | 0 |
| helidon/users | helidon-sockshop | https://github.com/helidon-sockshop/users | `64ec6f0af6e9269e7cc55b284a906d80555b61be` | 2021-07-02T13:20:59-07:00 | 80 | 0 |
| saleor/saleor | saleor | https://github.com/saleor/saleor | `b53cd6818e1bfa31037f27285a248bd89aa1dd06` | 2026-12-15T12:49:50+01:00 | 4741 | 2 |
| saleor/storefront | saleor | https://github.com/saleor/storefront | `e6d340a5173a0bad79f5105698b6d22a0fa96feb` | 2026-12-16T12:56:59+01:00 | 1109 | 0 |
| openim/chat | openimsdk | https://github.com/openimsdk/chat | `73e7b82a64fdc997a415f3a55f697e0c5800f1d1` | 2026-07-22T07:46:51+00:00 | 253 | 0 |
| openim/open-im-server | openimsdk | https://github.com/openimsdk/open-im-server | `a101d85ec16cc21bec60005169725adc1ae5649a` | 2026-11-10T08:35:07+00:00 | 692 | 1 |
| openim/openim-sdk-core | openimsdk | https://github.com/openimsdk/openim-sdk-core | `5c9670c7fe9a2d5993f5ef6964852d391470f40f` | 2026-11-17T07:48:21+00:00 | 323 | 0 |
| acmeair/acmeair-bookingservice-java | blueperf | https://github.com/blueperf/acmeair-bookingservice-java | `434163e5c73472e5d58de75ee5dd8f7840711953` | 2025-11-24T11:25:54-06:00 | 69 | 0 |
| acmeair/acmeair-customerservice-java | blueperf | https://github.com/blueperf/acmeair-customerservice-java | `f5a94530e6109743b72fb77546b14847bc4e227d` | 2025-11-24T11:25:18-06:00 | 67 | 0 |
| acmeair/acmeair-flightservice-java | blueperf | https://github.com/blueperf/acmeair-flightservice-java | `42f7d75d499b7812bbecbdb1d1f044e92ce34174` | 2025-11-24T11:24:10-06:00 | 65 | 0 |
| mojaloop/central-ledger | mojaloop | https://github.com/mojaloop/central-ledger | `b8afdf9df18a392280f014247b26377fccd819c9` | 2026-12-16T20:44:26+00:00 | 880 | 0 |
| mojaloop/ml-api-adapter | mojaloop | https://github.com/mojaloop/ml-api-adapter | `2c570d7dc898235ffa77760f7bad1dd21a485d35` | 2026-12-02T11:03:03+00:00 | 137 | 0 |
| gitlab/gitaly | gitlab-org | https://gitlab.com/gitlab-org/gitaly | `7e0e2bc7c77571b9d950d3c146cbdbfd056e0d8b` | 2026-12-16T17:18:58-05:00 | 2205 | 4 |
| gitlab/gitlab-shell | gitlab-org | https://gitlab.com/gitlab-org/gitlab-shell | `de00bfb36ee2f2c23683ee609a3515bc108f37b4` | 2026-12-16T21:46:19+00:00 | 247 | 0 |
| openstack/cinder | openstack | https://opendev.org/openstack/cinder | `d72d4401891a8610653a46332ab7a58848f8b928` | 2026-12-17T07:57:21+00:00 | 3830 | 0 |
| openstack/nova | openstack | https://opendev.org/openstack/nova | `9c79ecae6f95b19d4bfda9551aea5800f2455ae1` | 2026-12-14T22:56:35+01:00 | 4856 | 2 |
| aosp/recovery | platform/bootable | https://android.googlesource.com/platform/bootable/recovery | `9565b5ee790a4ae7acd0c6c04a2b3e0c7eeced3c` | 2025-03-10T12:27:29-07:00 | 839 | 2 |
| aosp/update_engine | platform/system | https://android.googlesource.com/platform/system/update_engine | `dc84c2552b2d4cf00d2a843cb1c091d99d0499f1` | 2025-03-12T17:08:11-07:00 | 480 | 1 |
