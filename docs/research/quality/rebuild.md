# 构建与复核说明

本目录中的 Markdown 文件是正文唯一来源。生成器按固定顺序收录全部分册，重写内部链接，按文件路径与原文摘要标识每篇。流程图来自 Markdown 中的 flow 代码块，每行用竖线分开步骤和说明。在离线报告中可点开放大。浏览器无脚本时仍可读全文并使用目录链接。

## 在资料目录复核

Python 需要 markdown-it-py 4.0.0 和 beautifulsoup4 4.13.4。浏览器检查需要本机 Chrome、Node.js 以及 playwright-core，可用工作区 web 目录的依赖或当前 Node 环境。生成与检查均不要求运行代码图谱、被研究项目或在线模型。

```sh
python3 build.py
python3 verify.py --preflight
node check-browser.cjs
python3 verify.py
```

单页正文已内嵌，外部资料链接需要联网。左栏按章节浏览。左侧项目库可用名称、编号、领域、类型和深度筛选，同步缩小右侧项目目录，145 份详情仍保留在原页。顶栏查找覆盖全部文章，可前后跳转。对比表点击列名排序，打印时可用浏览器页面设置。窄屏表格允许在表内横向滚动。

## 核对方式

verify.py 重新从 Markdown 生成页面，逐篇比对来源摘要，并使用独立解析的段落、标题、表格、代码和链接核对正文。另复算项目与指标得分。check-browser.cjs 在断网浏览器中核对导航、搜索、筛选、排序、图示、桌面和窄屏。包内的 verification.json 与 browser.json 记录最终检查。外部地址只检查引用结构，不承诺未来可访问。
