# Tasks · 005 持续评测与工程闭环

按序执行，平行准备只读材料。每阶段先反例再实现再复核。返工重跑全部依赖。

## Phase 0 · 冻结范围与证据 [US1]

- [x] T001 [US1] 复现并保留反例「基线变动或检查缺项」，见 docs/changes/CA-LOOP-01/r1/scope.json AC-P0
- [x] T002 [US1] 在 specs/005-engineering-loop/spec.md 实现保留原始基线、职责、验收条件和版本。依照 data-model.md 核查 Gate.stage
- [x] T003 [US1] 按 docs/changes/CA-LOOP-01/r1/plan.json 复验 P0 正反例，保留输出和依赖结果

## Phase 1 · E06–07 指标及裁决 [US2]

- [x] T004 [US2] 复现并保留反例「空分母误过、无关任务绑定、无终判却报可信」，见 docs/changes/CA-LOOP-01/r1/scope.json AC-P1
- [x] T005 [US2] 在 docs/metrics/atlas_metrics.py 实现按类型判定 38 项指标并保存双标和未决。依照 data-model.md 核查 Metric.code、Metric.kind
- [x] T006 [US2] 按 docs/changes/CA-LOOP-01/r1/plan.json 复验 P1 正反例，保留输出和依赖结果

## Phase 2 · M28–31 分析依据 [US3]

- [x] T007 [US3] 复现并保留反例「跨权限复用、互斥混合或错误唯一绑定」，见 docs/changes/CA-LOOP-01/r1/scope.json AC-P2
- [x] T008 [US3] 在 internal/semantic 实现保留构建条件、分支身份、调用位置和降级。依照 data-model.md 核查 Snapshot.scope
- [x] T009 [US3] 按 docs/changes/CA-LOOP-01/r1/plan.json 复验 P2 正反例，保留输出和依赖结果

## Phase 3 · M32–34 跨仓验证 [US4]

- [x] T010 [US4] 复现并保留反例「残缺契约确证、错证通过或等价正例误拦」，见 docs/changes/CA-LOOP-01/r1/scope.json AC-P3
- [x] T011 [US4] 在 internal/analysis 实现展示双端依据和每处缺口，遵守预算。依照 data-model.md 核查 Claim.relation、Evidence.refs
- [x] T012 [US4] 按 docs/changes/CA-LOOP-01/r1/plan.json 复验 P3 正反例，保留输出和依赖结果

## Phase 4 · M35–36 增量与导出 [US5]

- [x] T013 [US5] 复现并保留反例「误报零移除或空证据通过」，见 docs/changes/CA-LOOP-01/r1/scope.json AC-P4
- [x] T014 [US5] 在 internal/intel/cache.go 实现变更可比性与阻断原因可追溯。依照 data-model.md 核查 Snapshot.removed
- [x] T015 [US5] 按 docs/changes/CA-LOOP-01/r1/plan.json 复验 P4 正反例，保留输出和依赖结果

## Phase 5 · E08–10 题库与回归 [US6]

- [x] T016 [US6] 复现并保留反例「污染、失踪、错版、超时被当成成功」，见 docs/changes/CA-LOOP-01/r1/scope.json AC-P5
- [x] T017 [US6] 在 scripts/measurement/benchmark.py 实现清单保留失败、缺失、冲突与分层差异。依照 data-model.md 核查 Case.id、Attempt.id
- [x] T018 [US6] 按 docs/changes/CA-LOOP-01/r1/plan.json 复验 P5 正反例，保留输出和依赖结果

## Phase 6 · E11–14 度量与打回 [US7]

- [x] T019 [US7] 复现并保留反例「撤权可见、重复计费、缺失填零、旧结果准出」，见 docs/changes/CA-LOOP-01/r1/scope.json AC-P6
- [x] T020 [US7] 在 scripts/measurement/ledger.py 实现去重、恢复、隔离、追证、打回和下游失效可验证。依照 data-model.md 核查 Event.id、Review.version
- [x] T021 [US7] 按 docs/changes/CA-LOOP-01/r1/plan.json 复验 P6 正反例，保留输出和依赖结果

## Phase 7 · 全局复审 [US8]

- [x] T022 [US8] 复现并保留反例「借历史分数或模拟结果替代生产审批」，见 docs/changes/CA-LOOP-01/r1/scope.json AC-P7
- [x] T023 [US8] 在 docs/changes/CA-LOOP-01/README.md 实现留存逐项证据、差异、失败和独立裁决。依照 data-model.md 核查 Gate.stage
- [x] T024 [US8] 按 docs/changes/CA-LOOP-01/r1/plan.json 复验 P7 正反例，保留输出和依赖结果
