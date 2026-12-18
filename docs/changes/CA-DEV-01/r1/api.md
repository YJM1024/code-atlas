# 本地工作台 API · r1

同源 HTTP。GET /api/state?since=0 获取 State（since 只过滤事件）。POST /api/action JSON 写入，客户端均发 X-Atlas-Client: web 或 cli。失败非 2xx {error:string}，刷新读取。首次运行回环地址、单工作区编辑者，正式批准和权限管理须另发 Authorization: Bearer <owner.key 内容>，令牌由本地负责人保存，只在操作时输入，不存浏览器。可配置普通访问令牌。网页可选 Bearer 作为访问令牌。

```ts
type Repo = {id:string,url:string,ref:string,commit?:string,time?:string}
type Environment = {id:string,name:string,revision:number,repos:Repo[],catalog:boolean}
type Design = {question:string,entry:string,before:number,after:number,group:string,columns:string[],maxTasks:number}
// group 可用 / 切分多级需求，最深叶子为 question。columns 为空代表完整结果，否则列 ID 子集。
type Node = {id:string,version:number,stage:number,at:string,actor:string,reason:string,design:Design,fact?:string}
type Run = {id:string,attempt:number,status:string,message:string,started:string,finished?:string,env:Environment}
type Fact = {id:string,version:number,digest:string,node:string,at:string,design:Design,env:Environment,result:Result,issues:string[],base:string,versions:Record<string,number>}
// Result 见仓库 internal/analysis/types.go 小写 json 字段，数组可能为 null。versions 以 requirement:R1、conclusion:C1、evidence:E2、source:S-O 等作为键。Fact.version 是场景版本。
type Comment = {id:string,at:string,fact:string,target:string,text:string,actor:string,resolved:boolean}
type Event = {seq:number,at:string,scenario:string,message:string}
type Check = {id:string,scenario:string,base:string,status:string,at:string,message:string,changes:string[],run?:string,fact?:string}
type Scenario = {id:string,name:string,env:string,revision:number,version:number,stage:number,design:Design,nodes:Node[],facts:Fact[],comments:Comment[],candidate:string,baseline:string,published:string[],run?:Run,interval:number,next?:string,versions:Record<string,string>}
// versions 为 { "1":"active"|"published"|"abandoned" }，published 为正式事实ID列表。baseline 及 candidate 为 Fact.id，空为 ""。
// stage 1需求 2试点 3设计 4计划 5生产 6评审 7已发布/监控。Run.status running/paused/failed/done。Check.status checking/analyzing/paused/pending/unchanged/failed/review/published/stale。
type State = {envs:Environment[],scenarios:Scenario[],checks:Check[],events:Event[],seq:number,denied:string[]}
// 初始已有 sockshop 环境，不造场景。所有数组读取时兼容 null。
type Action = {op:string,requestId:string,scenario?:string,revision?:number,name?:string,env?:Environment,envId?:string,design?:Design,reason?:string,stage?:number,digest?:string,fact?:string,target?:string,text?:string,interval?:number,check?:string}
// 回应 {state:State, id?:string, preview?:Result, replay?:boolean}。scenario 操作携带 revision，重复请求用原 requestId。id 为创建的场景/环境/检查等标识。
```

| op | 约束和效果 |
| --- | --- |
| environment | env 含 id、name、repos、catalog，更新需原 revision，新建 revision=0。repo.id 如 gh/payment，url 为 https://github.com/helidon-sockshop/payment，ref 为提交或分支 |
| create | name,envId,design 创建场景，返回 id。示例 entry 为 gh/payment，before=100 after=50，maxTasks=32 |
| advance | 可提交 design，从 1→2、2→3、3→4。4 为确认计划，可显示锁定输入和任务预算 |
| preview | 第2阶段，传 design，同步分析，返回 preview 仅临时展示。可比较多个版本，仅采纳 design 时提交 advance |
| run | 第4阶段启动异步生产，5 执行中，成功进入6。失败可 retry。pause、resume 暂停与继续 |
| rollback | 第2–6阶段，stage 为更早阶段，reason 必填。单线追加，旧候选失效 |
| approve | 第6阶段，digest 为当前候选摘要，人工审批并发布，需 owner.key |
| change | 第7阶段，reason 必填，开启新需求，旧基线保留 |
| monitor | 有基线可配置 interval 秒，0 停用。check 立即检查。recheck 带 check ID 重新检查失败或待处理差异，失败分析使用 retry，暂停使用 resume。轮询状态 |
| comment | fact、target（实体/字段/选区定位，如 conclusion:C1/row:80/col:delivery）、text。resolve 的 target 为评论 id |
| deny / allow | target 为仓库 ID，仅 owner.key 可更改工作区权限 |

场景操作以外的 environment、create、deny、allow 不传 scenario。审批不通过由 rollback 退回。运行、监控和重试期间每 1–3 秒刷新，待办与失败不要静默丢弃。

## 可选字段和运行定位

这里列出接入所需的最小视图。完整格式以 [Go 契约](../../../../internal/app/types.go) 和[分析结构](../../../../internal/analysis/types.go) 为准。每份 Fact 还包含 requirements、run、refs 和 entities。entities 以类型与稳定 ID 为键，值包含 version 的 major、minor 两个整数及 references 指向的确切版本。当前写入使用整主版本与 minor=0，versions 为 UI 的主版本索引。每次尝试可查实际提交、环境摘要、阶段节点和时间。前端不应从场景版本推算实体或发布次数。

环境声明的仓库集合限定本工作区场景上限。要缩小场景检索范围，可新建仅含必要仓库的环境。deny 与 allow 对同地址别名同步生效。外部输入和审批前移动分支复核见[运行手册](../../../本地运行与验证.md)。
