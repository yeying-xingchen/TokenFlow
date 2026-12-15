# 网关性能基准与复测

## 指标口径

首字体验以客户端收到首个完整、可见的 SSE 事件为准。网关的 `first_token_ms` 可配置为语义事件或可见内容，两种口径可能对应不同事件。测量前记录所选模式。`response.created`、心跳和 HTTP 响应头的到达时间不能代替可见首字。

本地基准使用 Go 1.27.4、Linux amd64、Intel i7-11700K。对照版本为 `741c287a7`。SSE 采用内存上游和内存下游，固定四核，交替运行原版与优化版各五轮，表中报告中位数。每条流的请求上下文、响应对象和用量计数相互独立。

| 范围 | 对照 | 优化后 |
|---|---:|---:|
| Responses 原生转发，单个文本增量，处理开始到首次刷新 | 48.35 µs | 28.88 µs |
| Responses 透传，同一负载首次刷新 | 20.57 µs | 13.96 µs |
| 原生转发，128 个文本增量的整条流处理时间 | 1.026 ms | 0.526 ms |
| 透传，128 个文本增量的整条流处理时间 | 0.570 ms | 0.211 ms |
| 四并发原生转发，开启心跳和空闲超时 | 3,547 流/秒 | 7,717 流/秒 |
| 同一四并发负载，每条流的堆分配 | 162,038 B / 2,080 次 | 80,500 B / 518 次 |
| Responses 入口字段、工具历史归一化和校验，约 1 MiB，三轮 | 5.38 ms | 0.40 ms |

串行 SSE 用例包含前导元数据、文本增量和结束帧。四并发用例每条流包含创建事件、128 个文本增量和结束事件。入口基准只计量所列校验步骤。各项不能直接相加。模型每个增量可携带任意数量的 token，`deltas/s` 只统计转发事件。网络、排队、模型推理和客户端渲染需要在实际链路中另测。

## 复测命令

在 `backend` 目录运行。比较不同版本时使用相同的测试负载、CPU 配额、Go 版本和运行轮次。入口基准在旧版本使用依次执行的三个归一化函数与原有的 `validateFunctionCallOutputRequest`。HTTP 客户端命中基准每次实际查找缓存，历史上仅做指针赋值的基准结果不适用。

```sh
go test -mod=readonly -tags=unit -run '^$' -cpu=4 -benchmem -count=5 -benchtime=450ms \
  -bench '^BenchmarkOpenAISSEForward(Parallel)?$' ./internal/service
go test -mod=readonly -tags=unit -run '^$' -cpu=4 -benchmem -count=3 -benchtime=600ms \
  -bench '^BenchmarkResponsesIngressGates$' ./internal/handler
go test -mod=readonly -tags=unit -run '^$' -cpu=4 -benchmem -count=3 -benchtime=300ms \
  -bench '^BenchmarkHTTPUpstream(ProxyClient|ParallelAcquire)$' ./internal/repository
go test -mod=readonly -tags=unit -run '^$' -cpu=4 -benchmem -count=3 -benchtime=500ms \
  -bench '^BenchmarkAccountsLoadBatchCacheHit$' ./internal/service
```

Redis 基准会申请和释放槽位、维护索引。`TEST_REDIS_URL` 应指向隔离测试实例。未设置时仓储基准自动跳过。

```sh
go test -mod=readonly -run '^$' -cpu=4 -benchmem -count=3 -benchtime=500ms \
  -bench '^BenchmarkConcurrencyCache$' ./internal/repository
```

Redis 8.0.2 使用本机 Unix socket。四并发三轮中位数，抢槽加释放从 33.85 µs/op 降至 25.37 µs/op，100 账号负载查询从 224.81 µs/op 降至 189.42 µs/op。账号或用户槽位释放从四轮交互减少到两轮。批量负载短缓存命中仍受 TTL 约束，申请槽位时依旧由 Redis 原子检查并发上限。

## PostgreSQL

在 PostgreSQL 17 的隔离实例应用项目迁移，用 60 万条合成日志、256 个账号、2 万用户预热后交替执行两版查询。使用 `EXPLAIN (ANALYZE, BUFFERS, TIMING OFF)` 的执行时间，取七轮中位数。宽窗覆盖全部日志，分钟窗覆盖末尾 600 条。账号配额传入 128 个账号。端点统计的原始路径组合只有 63 种，路径越分散，预聚合能减少的行数越少。

| 查询 | 对照 | 优化后 |
|---|---:|---:|
| Gemini 配额，分钟窗 | 1.130 ms | 0.593 ms |
| Gemini 配额，宽窗 | 285.46 ms | 117.44 ms |
| 端点用量统计，宽窗 | 720.96 ms | 146.50 ms |
| 消费排行前 12 名，宽窗 | 377.53 ms | 183.25 ms |

三个查询均对宽窗、分钟窗和空窗执行双向 `EXCEPT ALL` 校验。重点检查计费快照、空值时长、规范化路径、排名并列和全窗口总计。在有 Docker 测试环境的机器上，可以直接使用仓库集成测试复核语义。

```sh
go test -mod=readonly -tags=integration -count=1 ./internal/repository \
  -run '^TestUsageLog(_|RepositoryGet)(Get)?(StatsWithFilters|GeminiUsageTotalsBatch|UserSpendingRanking|UpstreamModelMismatchFilterAndPartialIndex)'
go test -mod=readonly -tags=integration -count=1 ./internal/repository \
  -run '^TestAccountRepoSuite$/^Test(UpdateSessionWindow.*|UpdateExtra_SchedulerNeutralSkipsOutboxAndSyncsFreshSnapshot)$'
```

## 上线观察

- 使用同一模型、输入长度、并发度和缓存命中条件，分别记录客户端可见首字 P50/P95/P99、生成阶段 token/s、成功率、重试率和请求排队时间。按渠道和请求类型分组，避免把模型切换带来的差异计入网关收益。
- 同时对照数据库等待连接时间、慢查询、Redis 延迟、CPU 和每请求分配。此次未提高连接池或业务并发上限。配置了显式数据库密码时，连接池在初始化时读取 PostgreSQL 连接选项，运行中修改 `PG*` 环境变量后需重建连接池才能生效。
- 首个可见事件需完整刷出，后续事件允许合并刷新。验证首输出前可故障切换、断连后仍能收集用量，并核对窗口切换后的调度快照和计费结果。
