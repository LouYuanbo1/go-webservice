---
name: "go-webservice-guide"
description: "Guides reading, using and extending the go-webservice Go library (cache, db, dbcache, breaker, event, limiter, monitor, trace). Invoke when working in this repo or with its packages."
---

# go-webservice 项目指南

本 skill 帮助 Agent 快速读懂、正确使用并安全扩展 `github.com/LouYuanbo1/go-webservice` 库。

## 项目速览

- 模块路径：`github.com/LouYuanbo1/go-webservice`，Go 版本要求 `go 1.27.0`（大量使用 Go 1.27 泛型方法），MIT 协议。
- 定位：面向 Web 服务的 Go 封装库集合，每个一级目录是独立可单独引入的包。
- 文档入口：`README.md`（中文）、`README.en.md`、`README.ru.md`，其中组件表格与示例是最权威的用法说明；单测是最好的可执行示例。
- 核心设计原则：
  - 统一 `context.Context` 贯穿所有 I/O 方法。
  - 配置结构体 + 函数式 Option（`WithXxx`）组合。
  - 泛型方法提供类型安全 API（如 `Client.Get[T]`、`DB.Find[T]`、`TypedBus.Publish[T]`）。
  - 统一错误体系：各包 `errors.go` 定义 sentinel 错误 + `errorx` 工厂包装，`errors.Is` 可判定。

## 组件地图

| 包 | 目录 | 职责 | 关键文件 / 入口 |
|---|---|---|---|
| `errorx` | `errorx/` | 带包名/操作/详情/原始错误链的错误类型与工厂 | `errorx.go` |
| `singleflightx` | `singleflightx/` | 并发请求合并（防缓存击穿），含泛型版 | `singleflightx.go`、`typed_singleflightx.go` |
| `breaker` | `breaker/` | Google SRE 自适应熔断器（滑动窗口 + 概率拒绝 + 降级） | `breaker.go`、`options.go` |
| `cache` | `cache/` | 统一缓存接口 `Cache` 与泛型封装 `Client` | `cache.go`、`client.go` |
| `cache/driver/local` | `cache/driver/local/` | 基于 freecache 的本地缓存驱动 | `local.go`、`config.go` |
| `cache/driver/redis` | `cache/driver/redis/` | Redis 缓存驱动，可选内建熔断 Hook | `redis.go`、`config.go`、`breakerhook.go` |
| `dbcache` | `dbcache/` | 缓存层公共配置（TTL、安全间隙、TTLOption） | `config.go`、`options.go` |
| `dbcache/gormc` | `dbcache/gormc/` | GORM 的 Cache-Aside 缓存层（单条/二级/事务） | `dbc.go` |
| `dbcache/antc` | `dbcache/antc/` | ant ORM 的整库缓存层（跨表闭包 + 缓存失效） | `dbc.go` |
| `db/gormx` | `db/gormx/` | GORM 增强封装：熔断 + 泛型 + Trace + 初始化 | `db.go`、`executor.go`、`init.go`、`model.go` |
| `db/antx` | `db/antx/` | ant ORM 的 Context 级熔断拦截器 | `breaker.go`、`trace.go` |
| `event` | `event/` | 泛型事件总线：`TypedBus`、`LocalBus`、Codec、Option | `bus.go`、`typedbus.go`、`localbus.go` |
| `event/driver/redis` | `event/driver/redis/` | Redis Pub/Sub 事件驱动 | `bus.go`、`config.go` |
| `event/driver/rabbitmq` | `event/driver/rabbitmq/` | RabbitMQ topic 交换机事件驱动 | `bus.go`、`config.go` |
| `limiter` | `limiter/` | Redis Lua 令牌桶限流，Redis 故障时降级本地限流 | `tokenlimiter.go`、`tokenscript.lua` |
| `monitor` | `monitor/` | Prometheus HTTP 指标中间件 | `monitor.go` |
| `monitor/parser` | `monitor/parser/` | Prometheus 指标解析、聚合与示例 dashboard/websocket | `parser.go`、`ws/websocket.go` |
| `trace` | `trace/` | OpenTelemetry TracerProvider 初始化与 Context 取 Tracer | `trace.go` |

依赖方向（修改时注意不要引入反向依赖）：`errorx` / `singleflightx` / `breaker` 为底座；`cache` 依赖 `singleflightx`；`cache/driver/redis` 依赖 `breaker`；`db/gormx` 依赖 `breaker` + `errorx`；`db/antx` 依赖 `breaker`；`dbcache` 系列依赖 `cache` 与对应 ORM 封装。

## 核心 API 速查

### errorx

```go
var ErrInternal = errors.New("internal error")
err := errorx.New("service", ErrInternal, "Method")
err = errorx.Wrap("service", ErrInternal, cause, "Method")
err = errorx.WrapWithDetails("service", ErrInternal, cause, "Method", "details")
if errorx.IsAny(err, ErrInternal, gorm.ErrRecordNotFound) { ... }

f := errorx.NewFactory("service") // 绑定包名，f.New / f.Wrap / f.WrapWithDetails
```

`*errorx.Error` 字段：`PkgName`、`Kind`、`Op`、`Details`、`Cause`；实现 `Error()`、`Unwrap()`、`Is()`。

### breaker

```go
b := breaker.NewGoogleBreaker(
    breaker.WithName("db-breaker"),     // 默认 "google-breaker"
    breaker.WithK(1.5),                 // 越大越敏感
    breaker.WithProtection(5),          // 保护放行数
    breaker.WithWindow(10*time.Second), // 滑动窗口
    breaker.WithBuckets(40),
    breaker.WithRejectCallback(func() { ... }),
)
err := b.Do(ctx, func(ctx context.Context) error { ... })
err = b.DoWithAcceptable(ctx, req, func(err error) bool { ... })
err = b.DoWithFallback(ctx, req, func(err error) error { ... })
err = b.Allow(); b.MarkSuccess(); b.MarkFailure() // Before/After 拦截式用法
total, accepts, rate := b.GetMetrics()
b.Reset()
```

熔断拒绝时返回 `breaker.ErrServiceUnavailable`。

### cache 与驱动

```go
type Cache interface {
    Set(ctx, key string, val any, ttl time.Duration) error
    Get(ctx, key string, val any) error
    Take(ctx, key string, val any, query func(val any) error, ttl time.Duration) error
    Del(ctx, keys ...string) error
}
```

`cache.Client` 泛型封装：

```go
client := cache.NewClient(cacher)
client.Set(ctx, "k", val, ttl)                      // 泛型 T
client.Get(ctx, "k", &val)                          // val *T
client.Take(ctx, "k", &val, func(v *T) error { ... }, ttl) // 回源回调接收 *T
client.Del(ctx, "k1", "k2")
client.GetRawCache()                                // 取底层 Cache
```

驱动创建：

```go
// 本地
lc, err := local.NewLocalCache(&local.Config{CacheSize: 100 * 1024 * 1024}, singleflightx.NewSingleFlight())
client := cache.NewClient(lc)
// 或直接 local.NewClient(&local.Config{...})

// Redis
rc, err := redis.Init(&redis.Config{Host: "localhost", Port: 6379, Protocol: 2, UnstableResp3: true, EnableBreaker: true})
cacher := redis.NewRedisCache(rc, singleflightx.NewSingleFlight())
client := cache.NewClient(cacher)
// 或直接 redis.NewClient(&redis.Config{...}, hooks...)
```

注意：`Protocol` 必须为 2（RESP3）以支持向量搜索等能力；`EnableBreaker: true` 时 `Init` 自动挂载 `BreakerHook`。

### dbcache / gormc / antc

```go
type dbcache.Config struct {
    TTL                                time.Duration `mapstructure:"ttl"`
    CacheSafeGapBetweenIndexAndPrimary time.Duration `mapstructure:"cache_safe_gap_between_index_and_primary"`
}
dbcache.WithTTL(time.Minute)                       // 单次调用覆盖 TTL
dbcache.BuildTTL(cfg, opts...)                     // 计算最终 TTL（cfg 可为 nil）
dbcache.SafeGap(cfg)                               // 安全间隙（cfg 为 nil 返回 0）
```

`gormc.NewDBCache(db *gormx.DB, c *cache.Client, cfg *dbcache.Config) *DBCache`：
- `GetXDB()`、`GetCache[T]`、`SetCache`、`DelCache`
- `Query[T]`（缓存优先回源）、`QueryIndex[T, ID]`（索引缓存 → 主键缓存 → DB，主键缓存 TTL = 索引 TTL + SafeGap）
- `Exec(ctx, exec, keys...)`（写库成功后删缓存）、`ExecNoCache`
- `QueryNoCache[T]`、`QueryRowsNoCache[T]`
- `Transaction(ctx, func(tx *gormx.Executor) error)`（直接透传）

`antc.NewDBCache[T, DB](db DB, c *cache.Client, cfg *dbcache.Config) *DBCache[T, DB]`：
- 泛型约束：`DB interface { *T; ant.Handle }`，业务 DB 结构体嵌入 `ant.Context` 即自动满足。
- `GetDB()`、`GetCache[V]`、`SetCache`、`DelCache`
- `Query[R](ctx, key, func(ctx, db DB) (*R, error), opts...) (*R, error)`
- `QueryIndex[R, ID](ctx, key, keyer, indexQuery, primaryQuery, opts...) (*R, error)`
  - `indexQuery` 返回 `(primaryKey ID, data *R, err error)`，一次查询同时回填主键缓存。
- `Exec(ctx, func(ctx, db DB) error, keys...)`、`ExecNoCache`
- `QueryNoCache[R]`、`QueryRowsNoCache[R]`
- `Transaction(ctx, fn func(tx *T) error, opts ...ant.TxOption)`（经 `ant.ContextOf(db).Tx` 透传；**事务内不要调用缓存层方法**，缓存层不感知事务）

### db/gormx

```go
xdb := gormx.NewDB(gormDB,
    gormx.WithBreaker(brk),                     // 默认新建 GoogleBreaker
    gormx.WithAcceptable(func(err error) bool { // 默认忽略 ErrRecordNotFound / ErrInvalidTransaction
        return errors.Is(err, gorm.ErrRecordNotFound)
    }),
)
```

- 链式方法（返回新 `*DB`）：`Build`、`Model[T, PT]`、`Table`、`Raw`、`Clauses`、`Select`、`Where`、`StructFilter`、`MapFilter`、`Order`、`OrderByColumn`、`OrderBy`、`Joins`、`InnerJoins`、`Limit`、`Offset`、`Unscoped`、`Omit`、`Group`、`Having`。
- 终结方法（经熔断器 + Trace）：`Exec`、`Create[T, PT]`、`CreateInBatches[T]`、`First[T, PT]`、`Find[T]`、`FindInBatches[T]`、`Count`、`Update`、`Updates[T, PT]`、`UpdatesByStruct[T, PT]`、`UpdatesByMap[T, PT]`、`Delete[T, PT]`、`DeleteByStruct[T, PT]`、`DeleteByMap[T]`、`Pluck[T]`、`Scan[T]`。
- `Transaction(ctx, func(tx *gormx.Executor) error)`：回调内使用 `*Executor`（同样支持链式与终结方法）。
- 泛型约束：`PointerModel[T any] interface { *T }`。
- 熔断打开时返回 `gormx.Wrap(ErrXxxFailed, breaker.ErrServiceUnavailable, op)`，用 `errors.Is(err, gormx.ErrFindFailed)` 等判定。
- 初始化：`gormx.InitGorm(&gormx.DBConfig{Type: "mysql"|"postgres", ...})`，支持连接池参数、日志级别、`SchemaFile` 执行初始化 SQL。
- 自动 Trace：每个终结方法创建 `gormx.*` span，`gorm.ErrRecordNotFound` 视为成功。

### db/antx

```go
db, err := ant.Open[AppDB](ctx, sqlite.Dialect, dsn, antx.WithBreaker())
// 或 antx.WithCustomBreaker(brk, acceptable)   // acceptable 为 nil 时使用 antx.DefaultAcceptable
```

- `DefaultAcceptable` 容忍 `nil`、`sql.ErrNoRows`、`sql.ErrTxDone`。
- 基于 `ant.WithInterceptor`：`Before` 调 `brk.Allow()` 准入，`After` 按真实结果 `MarkSuccess`/`MarkFailure`。
- 零侵入：不包装 `ant.Context` 或 `ant.Table[T]`。

### event

```go
// 字节负载接口
type Bus interface {
    Subscribe(topic string, handler EventHandler) (Subscription, error) // EventHandler func(ctx, payload []byte) error
    Publish(ctx context.Context, topic string, payload []byte) error
    Shutdown(ctx context.Context) error
}
```

- 分布式：`tb := event.NewTypedBus(rawBus, opts...)`；`tb.Subscribe[T](handler func(ctx, event T) error, opts...)`、`tb.Publish[T](ctx, event, opts...)`、`tb.Shutdown(ctx)`。默认主题 `event.<类型名>`。
- 本地：`lb := event.NewLocalBus()`，直接结构体派发不序列化，返回 `LocalSub`（可 `Unsubscribe()`）。LocalBus 刻意不实现 `Bus` 接口。
- 选项：`event.WithTopic("...")`、`event.WithFilter[T](func(T) bool)`、`event.WithCodec(codec)`；默认 `event.JSONCodec{}`。
- 驱动：`event/driver/redis.NewBus(&redis.Config{Host, Port, Password, DB})`；`event/driver/rabbitmq.NewBus(&rabbitmq.Config{Username, Password, Host, Port, VHost, Exchange})`（Exchange 默认 `event.bus`，topic 类型，每条订阅独占临时队列）。

### limiter

```go
lim := limiter.NewTokenLimiter(rate, burst int, store *redis.Client, key string)
lim.Allow(ctx)                       // = AllowN(ctx, time.Now(), 1)
lim.AllowN(ctx, now time.Time, n int) bool
```

Redis 故障时自动切换本地 `x/time/rate` 降级限流，后台每 100ms ping 检测恢复后切回。

### monitor

```go
mw, err := monitor.NewMetricsMiddleware(monitor.MetricsConfig{
    Namespace: "myapp",
    Subsystem: "api",
    CustomCollectors: nil, // 非 nil 时不注册默认指标
}, reg) // reg 为 nil 时使用 prometheus.DefaultRegisterer
mw.AddCustomCallback(func(m *monitor.RequestMetrics) { ... })
http.Handle("/api", mw.Handler(handler))
mw.Record(path, statusCode, durationSeconds)
```

- 默认注册 `http_requests_total{path,status}` 与 `http_request_duration_seconds{path}`。
- `monitor/parser` 提供 `ParseFromReader/URL/Bytes`、`GatherAndParse`、`FilterByLabel`、`FindFamilyByName`、`MetricFamily` 的 `Sum/Avg/Min/Max` 与 `RegisterCollectors`；`parser/ws` 与 `parser/dashboard` 提供示例看板。

### trace

```go
tp, err := trace.NewTracerProvider() // stdout 导出、1s 批量、全采样，并设为全局 Provider
defer tp.Shutdown(ctx)
tracer := trace.TracerFromContext(ctx) // 无有效 Span 时回退全局 Tracer
ctx, span := tracer.Start(ctx, "op")
defer span.End()
// trace.TraceName == "go-webservice"
```

## 常见组合用法

1. GORM + Redis 缓存：`gormx.NewDB` → `gormc.NewDBCache` → 读用 `Query`/`QueryIndex`，写用 `Exec(..., keys...)`，事务用 `Transaction`。
2. ant + Redis 缓存：`ant.Open(..., antx.WithBreaker())` → `antc.NewDBCache` → 闭包访问任意 `ant.Table`，跨表写后统一删 key。
3. 缓存击穿防护：`cache.Client.Take` 内部已用 singleflight 合并回源；需要自定义并发合并时用 `singleflightx.NewSingleFlight()` 或 `singleflightx.NewTypedSingleFlight[T]()`（`Do`/`DoEx`，`fresh` 标记是否为新计算）。
4. HTTP 入口：`limiter` 做限流中间件 + `monitor` 做指标中间件 + `trace` 埋点。
5. 进程内解耦用 `event.LocalBus`；跨进程用 `event.TypedBus` + Redis/RabbitMQ 驱动。

## 开发与测试约定

- 新增功能保持「配置结构体（带 `mapstructure` tag）+ `WithXxx` Option + `NewXxx` 构造函数」风格。
- 错误定义放在包内 `errors.go`：`const PkgName = "包名"`、`var errf = errorx.NewFactory(PkgName)`、sentinel 错误用 `errors.New(...)`，再暴露包级 `NewError/Wrap/WrapWithDetails`。
- 泛型约束使用 `PointerModel[T]` / `*T` 风格；调用处显式指定或让 Go 推断。
- 测试：使用 `testify/assert` 与 `testify/require`；外部依赖用替身：`miniredis` 模拟 Redis，`:memory:` SQLite（ant 用 `modernc.org/sqlite`，gorm 用 `gorm.io/driver/sqlite`）。不要依赖真实 MySQL/Postgres/RabbitMQ 服务。
- 示例测试放在 `example/` 子目录（如 `limiter/example`、`monitor/example`）。
- 不要新增未使用的依赖；依赖清单见 `go.mod`（注意区分直接依赖与 `// indirect`）。

## 验证命令

```bash
go build ./...
go vet ./...
go test ./...
# 针对性测试
go test ./dbcache/... ./cache/...
```

需要 Go 1.27 工具链；若环境版本不足会直接编译失败。

## 常见陷阱

- `antc`/`gormc` 的 `Transaction` 只透传事务，不处理缓存；事务内读写请用 `tx`，缓存失效在事务外通过 `Exec(..., keys...)` 或提交后手动 `DelCache`。
- `gormc.QueryIndex` 与 `antc.QueryIndex` 的 `indexQuery` 需要返回主键；`antc` 版同时返回 `data *R` 用于直接回填主键缓存，避免二次查库。
- `gormc`/`antc` 的 `Query` 回源回调返回错误时不写缓存；`antc.Query` 要求无结果返回 `ant.ErrNotFound`。
- `monitor.NewMetricsMiddleware` 默认会向 Registry 注册指标，重复创建会因重复注册报错，测试中请使用独立的 `prometheus.NewRegistry()`。
- `event` 默认主题由类型名推导为 `event.<TypeName>`；跨服务发布/订阅必须类型名一致或显式使用 `WithTopic`。
- `cache/driver/local` 的 TTL 以秒为单位传入 freecache（`int(ttl)` 截断）；使用 `time.Duration` 时注意小于 1s 的 TTL 会被截为 0。
- `limiter` 的 `rate` 必须大于 0，否则 `time.Second/time.Duration(rate)` 会除零 panic。
- `dbcache.Config` 传 `nil` 时 `BuildTTL` 返回 0 TTL，缓存实际不生效，生产使用务必显式配置 `TTL` 与 `CacheSafeGapBetweenIndexAndPrimary`。
- `gormx` 终结方法出错时返回的是原始错误或包装后的 `errorx` 错误，判定熔断请用 `errors.Is(err, breaker.ErrServiceUnavailable)` 或包级 sentinel。

## 探索建议

- 先读 `README.md` 的组件表格与示例，再读对应包的 `*.go` 导出声明（可用 `grep` 搜 `^func |^type `）。
- 单测文件是行为规范的最佳参考（如 `dbcache/antc/dbc_test.go` 展示了 miniredis + 内存 SQLite 的完整搭建）。
- 修改公共配置（`dbcache`、`cache` 接口、`breaker` 选项）时，全局搜索引用，避免破坏其他组件。