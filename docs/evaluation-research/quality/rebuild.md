# 构建、证据与复核顺序

从仓库的 `docs/evaluation-research/` 目录运行。Markdown 是报告正文的唯一来源，交互分母取自本目录的 replay.json。离线阅读只要打开 report.html。构建需要 Python 3.10+ 及 markdown-it-py 4.4.0。核验浏览器需要本机 Google Chrome、Node.js 和 playwright-core，本次复用工作区 web 的 1.66.0。脚本不启动网站、模型、被研究项目或远端服务。

## 核对固定证据

```sh
python3 -B quality/replay.py --check
python3 -B quality/checks.py
python3 -B quality/observe.py | diff -u quality/observation.json -
```

第一条只读 M18 的公开汇总、M21 的逐次数据、M27 初评与复评和 M36 RC1 的配对导出，重算并核对 SHA-256 与统计。去掉 --check 会重写本研究的 replay.json，只有有意建立新研究快照时才使用。第二条检查目录编号、全部卡片的字段、可提取比例和若干复杂算例。第三条对本地指标模块做七次只读计算，工作区继续演进时可产生预期差异。先查摘要，再审视观察结果，不追写旧版本。

项目侧独立核算可从仓库根运行以下两条命令。M18 验证拒绝记录仍然有效，M27 检查 520 条主导出。两者通过均不表示专业版获批。

```sh
python3 -B docs/changes/CA-PRO-01/verify_evidence.py
python3 -B scripts/sdk/verify_export.py docs/changes/CA-SDK-01/r1/runs/rc1/raw
```

## 生成及检查同一份页面

```sh
python3 -B build.py
node check-browser.cjs
python3 -B verify.py
```

浏览器核对直接打开 file 地址、关闭网络，分别读取桌面和手机宽度。逐章检查入口、正文、回退、表格过滤、全文检索、多分母算例、窄屏布局和外部请求。verify.py 从源文件重建内容，核对来源摘要、原表格、链接与浏览器记录，检查研究规模、资料深度、历史证据及验收分数。若改文，需重建页面和重新跑浏览器。只有旧浏览器记录时，摘要不匹配使验收失败。

最终证明材料为[静态复核](verification.json)、[浏览器记录](browser.json)、[历史复算](replay.json)、[指标合约观察](observation.json)。这些文件均保留在资料目录内，不写入产品或原验收目录。
