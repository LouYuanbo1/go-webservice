# Go WebService Library

[中文](README.md) | English | [Русский](README.ru.md)

A feature-rich Go library that provides a variety of practical utility components for Web service development. Deeply refactored using Go 1.27's generic methods for more elegant and type-safe APIs. Designed to simplify common Web development tasks and improve development efficiency and code quality.

## 📁 Component Structure

This project contains the following core components:

| Component | Directory | Description |
|-----------|-----------|-------------|
| **antx** | `db/antx` | Circuit-breaking middleware for the ant ORM (based on ant's native Interceptor) |
| **antc** | `dbcache/antc` | Whole-database cache layer for the ant ORM (cross-table operations + transaction passthrough) |
| **breaker** | `breaker/` | Google SRE adaptive circuit breaker with fallback support |
| **cache** | `cache/` | Unified cache interface with generic wrappers; supports local and Redis caches |
| **dbcache** | `dbcache/` | Shared configuration for the cache layer (TTL, safe gap, TTL options) |
| **errorx** | `errorx/` | Error handling utilities |
| **event** | `event/` | Generic event bus (in-process/distributed drivers: Local, Redis, RabbitMQ) |
| **gormc** | `dbcache/gormc` | GORM cache connection (Cache-Aside pattern) |
| **gormx** | `db/gormx` | Enhanced GORM ORM wrapper (circuit breaker + generics + Trace) |
| **limiter** | `limiter/` | Redis-based token bucket rate limiter with local fallback |
| **monitor** | `monitor/` | Prometheus metrics monitoring middleware |
| **singleflightx** | `singleflightx/` | Single-flight helper to prevent cache breakdown |
| **trace** | `trace/` | OpenTelemetry tracing |

## 🚀 Installation

Install with Go Modules:

```bash
go get github.com/LouYuanbo1/go-webservice
```

## 📦 Component Details

### 1. dbcache

**Purpose**: Shared configuration for the cache layer, used by both `dbcache/antc` and `dbcache/gormc`. Includes the default TTL, the "safe gap between index and primary-key cache" for two-level caching, and TTL options.

**Core types**:

```go
type Config struct {
    TTL                                time.Duration // Default cache expiration
    CacheSafeGapBetweenIndexAndPrimary time.Duration // Extra time the primary-key cache outlives the index cache
}

type TTLOption func(*ttl)

func WithTTL(value time.Duration) TTLOption // Override TTL for a single call
func BuildTTL(cfg *Config, opts ...TTLOption) time.Duration // Compute TTL from config and options
func SafeGap(cfg *Config) time.Duration // Compute the safe gap between index and primary-key cache
```

**Features**:
- `WithTTL` overrides the default TTL for a single call; all other calls fall back to the configured default
- `SafeGap` ensures the primary-key cache expires slightly later than the index cache, avoiding extra database hits caused by the primary key expiring before the index

### 2. cache

**Purpose**: Provides a unified cache interface with generic wrappers. Underlying drivers support a local cache (based on freecache) and a Redis cache; the top-level `Client` uses Go 1.27 generic methods to provide a type-safe API.

**Core interface**:

```go
// Cache is the underlying cache interface (implemented by drivers)
type Cache interface {
    Set(ctx context.Context, key string, val any, ttl time.Duration) error
    Get(ctx context.Context, key string, val any) error
    Take(ctx context.Context, key string, val any,
        query func(val any) error, ttl time.Duration) error
    Del(ctx context.Context, keys ...string) error
}

// Client is the generic wrapper
type Client struct{ Cache }

func NewClient(cache Cache) *Client
```

**Core methods** (generic version of `Client`):
- `Set[T any](ctx context.Context, key string, val T, ttl time.Duration) error` - Set a cache entry
- `Get[T any](ctx context.Context, key string, val *T) error` - Get a cache entry
- `Take[T any](ctx context.Context, key string, val *T, query func(val *T) error, ttl time.Duration) error` - Cache-aside handling (built-in singleflight merges refills)
- `Del(ctx context.Context, keys ...string) error` - Delete cache entries
- `GetRawCache() Cache` - Get the underlying cache interface

**Drivers**:
- `cache/driver/local`: `local.Config{CacheSize}` → `local.NewLocalCache(config, singleflightx.SingleFlight)`, exposing `GetLocalCache() *freecache.Cache`
- `cache/driver/redis`: `redis.Config{Host, Port, Password, DB, Protocol, UnstableResp3, EnableBreaker}` → `redis.Init(config, hooks...)` creates the connection, `redis.NewRedisCache(client, singleflightx.SingleFlight)` creates the cache, exposing `GetRedisClient() *redis.Client`

**Features**:
- Unified cache interface with multiple drivers (Local/Redis)
- Generic `Client` provides a type-safe API
- `Take` integrates singleflightx to prevent cache breakdown (concurrent requests are merged so only one hits the source)
- The Redis driver can embed a Google SRE circuit breaker hook (`EnableBreaker: true`) to prevent avalanche

**Usage example**:

```go
import (
    "context"
    "time"
    "github.com/LouYuanbo1/go-webservice/cache"
    "github.com/LouYuanbo1/go-webservice/cache/driver/local"
    "github.com/LouYuanbo1/go-webservice/singleflightx"
)

// Create a local cache
localConfig := &local.Config{
    CacheSize: 100 * 1024 * 1024,
}
cacher, err := local.NewLocalCache(localConfig, singleflightx.NewSingleFlight())
if err != nil {
    panic(err)
}

client := cache.NewClient(cacher)

// Set a cache entry (generic method)
err = client.Set(context.Background(), "user:1", User{ID: 1, Name: "John"}, time.Hour)

// Get a cache entry (generic method)
var user User
err = client.Get(context.Background(), "user:1", &user)

// Use Take to avoid cache breakdown (generic method)
var result User
err = client.Take(context.Background(), "user:1", &result, func(val *User) error {
    // Fetch data from the database
    *val = User{ID: 1, Name: "John"}
    return nil
}, time.Hour)
```

**Redis driver example**:

```go
import (
    "github.com/LouYuanbo1/go-webservice/cache"
    "github.com/LouYuanbo1/go-webservice/cache/driver/redis"
    "github.com/LouYuanbo1/go-webservice/singleflightx"
)

// Create the Redis configuration
redisConfig := &redis.Config{
    Host:          "localhost",
    Port:          6379,
    Password:      "",
    DB:            0,
    Protocol:      2,               // RESP3 protocol (required for vector search)
    UnstableResp3: true,            // Enable RESP3 support
    EnableBreaker: true,            // Enable the built-in circuit breaker
}

// Create the Redis client (BreakerHook is attached automatically when EnableBreaker is set)
redisClient, err := redis.Init(redisConfig)
if err != nil {
    panic(err)
}

// Create the Redis cache
cacher := redis.NewRedisCache(redisClient, singleflightx.NewSingleFlight())

client := cache.NewClient(cacher)
```

### 3. antc

**Purpose**: A **whole-database cache layer** for the ant ORM. It wraps your custom DB struct (embedding `ant.Context`); query and write closures can access any table directly, enabling cross-table operations and unified cache invalidation. Transactions are transparently forwarded to ant through ant's `Handle` interface.

**Core API**:

```go
// Type parameter constraint: DB must be *T and implement ant's Handle interface
// (a pointer to a business struct embedding ant.Context automatically satisfies it)
type DBCache[T any, DB interface {
    *T
    ant.Handle
}] struct{}

func NewDBCache[T any, DB interface { *T; ant.Handle }](db DB, c *cache.Client, cfg *dbcache.Config) *DBCache[T, DB]
```

- `GetDB() DB` — returns the underlying `*DB` for uncached native reads/writes
- `GetCache[V any](ctx, key string, val *V) error` — read a cache key directly
- `SetCache(ctx, key string, val any, opts ...dbcache.TTLOption) error` — write a cache key directly
- `DelCache(ctx, key ...string) error` — delete cache keys
- `Exec(ctx, exec func(ctx, db DB) error, keys ...string) error` — auto-delete associated caches after a write (can span any table)
- `ExecNoCache(ctx, exec func(ctx, db DB) error) error` — write without clearing caches
- `Query[R any](ctx, key string, query func(ctx, db DB) (*R, error), opts ...dbcache.TTLOption) (*R, error)` — cache-first single-row query
- `QueryIndex[R any, ID comparable](ctx, key string, keyer func(primary ID) string, indexQuery func(ctx, db DB) (primaryKey ID, data *R, err error), primaryQuery func(ctx, db DB, primaryKey ID) (*R, error), opts ...dbcache.TTLOption) (*R, error)` — two-level cache query
- `QueryNoCache[R any](ctx, query func(ctx, db DB) (*R, error)) (*R, error)` — query the DB directly (no cache)
- `QueryRowsNoCache[R any](ctx, query func(ctx, db DB) ([]*R, error)) ([]*R, error)` — query multiple rows directly (no cache)
- `Transaction(ctx, fn func(tx *T) error, opts ...ant.TxOption) error` — access data through `tx` inside the transaction

**Features**:

| Feature | Description |
|---------|-------------|
| **Cross-table operations** | Query/write closures hold the entire DB struct and can access any `ant.Table` |
| **Unified cache invalidation** | A single `Exec` write can delete multiple associated cache keys at once |
| **Two-level cache** | Index cache + primary-key cache + safe gap prevents penetration and inconsistency |
| **Transaction passthrough** | Transactions are forwarded to ant via ant's `Handle` interface; commit/rollback is managed by ant |

**Usage example**:

```go
import (
    "context"
    "time"

    "github.com/LouYuanbo1/go-webservice/cache"
    "github.com/LouYuanbo1/go-webservice/cache/driver/redis"
    "github.com/LouYuanbo1/go-webservice/dbcache"
    "github.com/LouYuanbo1/go-webservice/dbcache/antc"
    "github.com/LouYuanbo1/go-webservice/singleflightx"
    "github.com/skudra-go/ant"
    "github.com/skudra-go/ant/dialect/sqlite"
)

// Your custom DB struct: embedding ant.Context automatically satisfies the ant.Handle constraint
type AppDB struct {
    ant.Context
    Users ant.Table[User]
    Posts ant.Table[Post]
}

// Open the ant DB
ctx := context.Background()
db, _ := ant.Open[AppDB](ctx, sqlite.Dialect, ":memory:")

// Create the cache client
redisClient, _ := redis.Init(&redis.Config{Host: "localhost", Port: 6379})
cacher := redis.NewRedisCache(redisClient, singleflightx.NewSingleFlight())
cacheClient := cache.NewClient(cacher)

// Create the whole-database cache layer
cdb := antc.NewDBCache[AppDB, *AppDB](db, cacheClient, &dbcache.Config{
    TTL:                                20 * time.Second,
    CacheSafeGapBetweenIndexAndPrimary: 5 * time.Second,
})

// Cache-first query (the closure can access any table)
user, err := cdb.Query(ctx, "user:1", func(ctx context.Context, db *AppDB) (*User, error) {
    return db.Users.First(ctx, 1)
})

// Write + auto-delete caches
err = cdb.Exec(ctx, func(ctx context.Context, db *AppDB) error {
    _, err := db.Users.Insert(ctx, &User{Name: "John"})
    return err
}, "user:1")

// Cross-table transaction: use tx to access data inside the transaction
err = cdb.Transaction(ctx, func(tx *AppDB) error {
    _, err := tx.Users.Insert(ctx, &User{Name: "John"})
    return err
})
```

### 4. gormc

**Purpose**: A GORM cache layer implementing the Cache-Aside pattern, overlaying Redis caching on top of `gormx.DB`. Refactored with Go 1.27 generic methods to provide a type-safe cache API.

**Core methods**:
- `GetXDB() *gormx.DB` — returns the underlying `*gormx.DB`
- `GetCache[T any](ctx context.Context, key string, val *T) error` — get data from the cache
- `SetCache(ctx context.Context, key string, val any, opts ...dbcache.TTLOption) error` — write to the cache (custom TTL supported)
- `DelCache(ctx context.Context, keys ...string) error` — delete cache entries
- `Query[T any](ctx context.Context, key string, val *T, query func(ctx context.Context, db *gormx.DB, val *T) error, opts ...dbcache.TTLOption) error` — Cache-Through query: return on cache hit; on miss, load from DB and write through to cache
- `QueryIndex[T any, ID comparable](ctx context.Context, key string, val *T, keyer func(primary ID) string, indexQuery func(ctx context.Context, db *gormx.DB, val *T) (primaryKey ID, err error), primaryQuery func(ctx context.Context, db *gormx.DB, val *T, primaryKey ID) error, opts ...dbcache.TTLOption) error` — two-level cache query: index cache → primary-key cache → DB, solving cache penetration
- `Exec(ctx context.Context, exec func(ctx context.Context, db *gormx.DB) error, keys ...string) error` — execute a DB write and automatically delete associated cache keys
- `ExecNoCache(ctx context.Context, exec func(ctx context.Context, db *gormx.DB) error) error` — execute a DB operation without touching the cache
- `QueryNoCache[T any](ctx context.Context, val *T, query func(ctx context.Context, db *gormx.DB, val *T) error) error` — bypass the cache and query the DB directly (single row)
- `QueryRowsNoCache[T any](ctx context.Context, val *[]T, query func(ctx context.Context, db *gormx.DB, val *[]T) error) error` — bypass the cache and query the DB directly (multiple rows)
- `Transaction(ctx context.Context, fn func(tx *gormx.Executor) error) error` — transactional operation; the callback receives `*gormx.Executor`

**Features**:
- Cache-Aside pattern with automatic cache lifecycle management
- Two-level cache strategy (index cache + primary-key cache) with a safe gap to prevent data inconsistency
- Go 1.27 generic methods provide a type-safe API
- Transactions transparently passthrough the underlying `gormx.DB.Transaction`

**Usage example**:

```go
import (
    "context"
    "fmt"
    "time"

    "github.com/LouYuanbo1/go-webservice/cache"
    "github.com/LouYuanbo1/go-webservice/cache/driver/redis"
    "github.com/LouYuanbo1/go-webservice/dbcache"
    "github.com/LouYuanbo1/go-webservice/dbcache/gormc"
    "github.com/LouYuanbo1/go-webservice/db/gormx"
    "github.com/LouYuanbo1/go-webservice/singleflightx"
)

// Create the cache client
redisClient, _ := redis.Init(&redis.Config{Host: "localhost", Port: 6379})
cacher := redis.NewRedisCache(redisClient, singleflightx.NewSingleFlight())
cacheClient := cache.NewClient(cacher)

// Create the cache database (gormx.DB wraps *gorm.DB)
cacheDB := gormc.NewDBCache(gormx.NewDB(db), cacheClient, &dbcache.Config{
    TTL:                                20 * time.Second,
    CacheSafeGapBetweenIndexAndPrimary: 5 * time.Second,
})

// Cache-Through query: first miss loads from DB and caches; later hits return directly
var user User
err := cacheDB.Query(context.Background(), "user:1", &user,
    func(ctx context.Context, db *gormx.DB, val *User) error {
        return db.First(ctx, val, 1)
    },
)

// Write operation + auto-delete caches
err = cacheDB.Exec(context.Background(),
    func(ctx context.Context, db *gormx.DB) error {
        return db.Model(&User{}).Where("id = ?", 1).Update(ctx, "name", "Updated")
    },
    "user:1",
)

// Two-level cache query (index → primary key → DB)
var product Product
err = cacheDB.QueryIndex(context.Background(),
    "product:sku:abc123",
    &product,
    func(primary uint64) string { return fmt.Sprintf("product:%d", primary) },
    func(ctx context.Context, db *gormx.DB, val *Product) (uint64, error) {
        return getProductIDBySKU(ctx, db, "abc123")
    },
    func(ctx context.Context, db *gormx.DB, val *Product, primaryKey uint64) error {
        return db.First(ctx, val, primaryKey)
    },
)

// Transaction
err = cacheDB.Transaction(context.Background(), func(tx *gormx.Executor) error {
    var u User
    if err := tx.First(context.Background(), &u, 1); err != nil {
        return err
    }
    return tx.Model(&User{}).Where("id = ?", u.ID).Update(context.Background(), "age", 100)
})
```

### 5. gormx

**Purpose**: An enhanced GORM wrapper that overlays **circuit-breaker protection**, **generic type safety**, and **OpenTelemetry tracing** on top of the native GORM chain API. The API style matches GORM, so the learning curve is minimal.

**Architecture**:

```
DB {
    exec *Executor        // held directly; chain methods return a new DB (Executor itself is chainable)
    brk  breaker.Breaker  // all terminal methods are protected by the circuit breaker
    acceptable func(error) bool
}
```

- **Chain methods** (`Build`, `Model`, `Table`, `Raw`, `Clauses`, `Select`, `Where`, `StructFilter`, `MapFilter`, `Order`, `OrderByColumn`, `OrderBy`, `Joins`, `InnerJoins`, `Limit`, `Offset`, `Unscoped`, `Omit`, `Group`, `Having`) — return a new `*DB` with behavior identical to GORM.
- **Terminal methods** (`Exec`, `Create`, `CreateInBatches`, `First`, `Find`, `FindInBatches`, `Count`, `Update`, `Updates`, `UpdatesByStruct`, `UpdatesByMap`, `Delete`, `DeleteByStruct`, `DeleteByMap`, `Pluck`, `Scan`) — execute the actual SQL; results are wrapped by the circuit breaker's `DoWithAcceptable`.
- **Transaction** `Transaction(ctx, fn func(tx *Executor) error)` — opens a transaction; the callback receives `*Executor`.

**Three highlights**:

| Feature | Description |
|---------|-------------|
| **Circuit breaker** | All terminal methods automatically go through `DoWithAcceptable`, failing fast during database outages to prevent avalanche |
| **Generic safety** | Go 1.27 generic methods like `Create` and `Find` constrain `PointerModel[T]`, eliminating type errors at compile time |
| **Trace integration** | Every SQL operation automatically creates an OpenTelemetry span; `gorm.ErrRecordNotFound` is treated as a success |

**Options pattern**:
- `WithBreaker(brk breaker.Breaker)` — custom circuit breaker
- `WithAcceptable(acc func(err error) bool)` — custom error whitelist (by default ignores `gorm.ErrRecordNotFound` and `gorm.ErrInvalidTransaction`)

**Usage example**:

```go
import (
    "context"
    "time"

    "github.com/LouYuanbo1/go-webservice/breaker"
    "github.com/LouYuanbo1/go-webservice/db/gormx"
    "github.com/LouYuanbo1/go-webservice/errorx"
    "gorm.io/gorm"
)

type User struct {
    ID   uint   `gorm:"primaryKey"`
    Name string
    Age  int
}

// 1. Basic usage: no custom breaker (uses the default breaker)
db, _ := gorm.Open(...)
xdb := gormx.NewDB(db)

// Chain query
var users []User
err := xdb.Where("age > ?", 20).Order("id DESC").Limit(10).Find(context.Background(), &users)

// Create
user := &User{Name: "John", Age: 30}
err = xdb.Create(context.Background(), user)

// Batch create
batch := []*User{{Name: "A", Age: 20}, {Name: "B", Age: 21}}
err = xdb.CreateInBatches(context.Background(), &batch, 100)

// Aggregation
var count int64
err = xdb.Model(&User{}).Where("age > ?", 18).Count(context.Background(), &count)

// Transaction
err = xdb.Transaction(context.Background(), func(tx *gormx.Executor) error {
    var u User
    if err := tx.First(context.Background(), &u, 1); err != nil {
        return err
    }
    return tx.Model(&User{}).Where("id = ?", u.ID).Update(context.Background(), "age", 100)
})

// 2. Attach a custom circuit breaker
customBreaker := breaker.NewGoogleBreaker(
    breaker.WithName("db-breaker"),
    breaker.WithProtection(100),
    breaker.WithK(2),
    breaker.WithWindow(10*time.Second),
)

xdb = gormx.NewDB(db,
    gormx.WithBreaker(customBreaker),
    gormx.WithAcceptable(func(err error) bool {
        return errorx.IsAny(err, gorm.ErrRecordNotFound, gorm.ErrInvalidTransaction)
    }),
)

// From now on, all Create/Find/Update/Delete operations are automatically protected
err = xdb.Create(context.Background(), user)
```

### 6. antx

**Purpose**: An enhanced wrapper for the ant ORM that installs **circuit-breaker protection** for an entire Context based on ant's native **Interceptor middleware**. Thanks to ant's architecture (all statements are dispatched uniformly from `state.exec`), no wrapping of `ant.Context` or `ant.Table[T]` is required to intercept every SQL statement executed by any Session derived from that Context (including Table methods, query chains, SaveChanges, Raw, and transactions).

**Core API**:
- `WithBreaker(opts ...breaker.Option) ant.Option` — install the circuit-breaking middleware with zero configuration; the breaker is created once at `ant.Open`
- `WithCustomBreaker(brk breaker.Breaker, acceptable func(error) bool) ant.Option` — use a self-built breaker with a custom success predicate
- `DefaultAcceptable(err error) bool` — the default success predicate (tolerates `nil`, `sql.ErrNoRows`, `sql.ErrTxDone`)

**Features**:

| Feature | Description |
|---------|-------------|
| **Zero intrusion** | No need to wrap or inherit any ant type; `ant.Context` + `ant.Table[T]` structs are used as-is |
| **Context-level sharing** | The breaker is created once with `ant.Open` and shared by all Sessions; failure statistics accumulate across requests |
| **Full coverage** | `Before` performs admission checks before touching the database, rejecting fast when tripped; `After` writes the real result back to the window |

**Usage example**:

```go
import (
    "context"

    "github.com/LouYuanbo1/go-webservice/breaker"
    "github.com/LouYuanbo1/go-webservice/db/antx"
    "github.com/skudra-go/ant"
    "github.com/skudra-go/ant/dialect/sqlite"
)

// Business structs stay as-is, no upgrade ceremony required
type AppDB struct {
    ant.Context
    Users ant.Table[User]
    Posts ant.Table[Post]
}

// 1. Basic usage: zero configuration, default breaker
ctx := context.Background()
db, _ := ant.Open[AppDB](ctx, sqlite.Dialect, dsn, antx.WithBreaker())

// 2. Attach a self-built breaker
brk := breaker.NewGoogleBreaker(
    breaker.WithName("ant-db-breaker"),
    breaker.WithProtection(100),
    breaker.WithK(2),
    breaker.WithWindow(10*time.Second),
)
db, _ = ant.Open[AppDB](ctx, sqlite.Dialect, dsn, antx.WithCustomBreaker(brk, nil))

// From now on, all table operations on this Context and its derived Sessions are automatically protected
user, err := db.Users.First(ctx)
```

### 7. event

**Purpose**: A generic event bus. Provides type-safe generic `Subscribe`/`Publish` wrappers (`TypedBus`), backed by an in-process local bus (`LocalBus`) and distributed drivers (Redis Pub/Sub, RabbitMQ topic exchanges), with a built-in JSON codec.

**Architecture**:

```
Event object T
   │  TypedBus generic wrapper (codec + topic derivation + filtering)
   ▼
Bus interface (byte-payload transport layer)
   ├── event/driver/redis    (Redis Pub/Sub, fire-and-forget)
   └── event/driver/rabbitmq (RabbitMQ topic exchange, exclusive temporary queue)

LocalBus (in-process struct dispatch, no serialization, does not implement Bus)
```

**Core interface**:

```go
type Bus interface {
    Subscribe(topic string, handler EventHandler) (Subscription, error)
    Publish(ctx context.Context, topic string, payload []byte) error
    Shutdown(ctx context.Context) error
}

type Subscription interface {
    Unsubscribe()
}
```

**Generic wrapper (TypedBus)**:
- `NewTypedBus(raw Bus, opts ...Option) *TypedBus` — build on top of any `Bus` driver
- `Subscribe[T any](handler func(ctx context.Context, event T) error, opts ...Option) (Subscription, error)` — subscribe to events of a given type
- `Publish[T any](ctx context.Context, event T, opts ...Option) error` — publish an event of a given type
- `Shutdown(ctx context.Context) error` — shut down the bus

**Event options**:
- `WithTopic(topic string)` — custom topic (default `event.<type name>`)
- `WithFilter[T any](fn func(event T) bool)` — subscription filter; events returning false are ignored
- `WithCodec(c Codec)` — custom codec (default `JSONCodec`)

**Local bus (LocalBus)**:
- `NewLocalBus() *LocalBus` — in-process event bus that dispatches structs directly without serialization
- `Subscribe[T any](handler, opts...) LocalSub` — returns a local subscription that can be cancelled

**Distributed drivers**:
- `event/driver/redis.NewBus(&redis.Config{Host, Port, Password, DB})` — based on Redis Pub/Sub; messages are fire-and-forget and delivered concurrently to multiple subscribers
- `event/driver/rabbitmq.NewBus(&rabbitmq.Config{Username, Password, Host, Port, VHost, Exchange})` — based on a RabbitMQ topic exchange; the exchange defaults to `event.bus`, and each subscription gets an exclusive temporary queue that is auto-deleted (non-durable); only one subscriber per topic is allowed at a time; the message is re-queued if the handler returns an error

**Usage example**:

```go
import (
    "context"
    "log"

    "github.com/LouYuanbo1/go-webservice/event"
    "github.com/LouYuanbo1/go-webservice/event/driver/redis" // or rabbitmq
)

type OrderCreated struct {
    OrderID uint64
    UserID  uint64
}

// Create a distributed driver (Redis in this example)
bus, err := redis.NewBus(&redis.Config{Host: "localhost", Port: 6379})
if err != nil {
    panic(err)
}

// Generic wrapper
tb := event.NewTypedBus(bus)

// Subscribe: the topic event.OrderCreated is derived automatically
sub, err := tb.Subscribe(func(ctx context.Context, e OrderCreated) error {
    log.Printf("order %d created by user %d", e.OrderID, e.UserID)
    return nil
})
if err != nil {
    panic(err)
}
defer sub.Unsubscribe()

// Publish
err = tb.Publish(context.Background(), OrderCreated{OrderID: 1, UserID: 42})
```

**In-process local bus example**:

```go
bus := event.NewLocalBus() // in-process event bus that dispatches structs directly

unsub := bus.Subscribe(func(ctx context.Context, e OrderCreated) error {
    // Receive the struct directly in-process, no serialization
    return nil
})

err := bus.Publish(context.Background(), OrderCreated{OrderID: 2, UserID: 7})
```

### 8. trace

**Purpose**: OpenTelemetry tracing. Provides `TracerProvider` initialization and helpers to recover a Tracer from the Context; `gormx` has built-in auto-instrumentation.

**Core API**:
- `NewTracerProvider() (*sdkTrace.TracerProvider, error)` — create a TracerProvider with a stdout exporter (batch export, 1s batch timeout, head-always sampling) and register it as the global provider
- `TracerFromContext(ctx context.Context) oteltrace.Tracer` — recover the Tracer of the corresponding provider from the Span in the Context (falls back to the global Tracer when there is no active Span)
- `TraceName = "go-webservice"` — the library's default Tracer name

**Usage example**:

```go
import (
    "context"

    "github.com/LouYuanbo1/go-webservice/trace"
)

// Initialize the Tracer Provider (usually at application startup)
tp, err := trace.NewTracerProvider()
if err != nil {
    panic(err)
}
defer tp.Shutdown(context.Background())

// Obtain the Tracer in business code and create a Span
tracer := trace.TracerFromContext(ctx)
ctx, span := tracer.Start(ctx, "business.op")
defer span.End()

// Note: every SQL operation in db/gormx also automatically creates a gormx.* span
```

### 9. errorx

**Purpose**: Provides a unified error handling mechanism that improves readability and traceability of error information.

**Core type**:

```go
// Error is an error type carrying contextual information
type Error struct {
    PkgName string // package name
    Kind    error  // predefined error kind (sentinel error)
    Op      string // operation name
    Details string // additional details
    Cause   error  // original error (supports Unwrap)
}
```

**Core functions**:
- `New(pkgName string, kind error, op string) error` — create a contextual error
- `Wrap(pkgName string, kind, cause error, op string) error` — create an error wrapping the original error (cause)
- `WrapWithDetails(pkgName string, kind, cause error, op, details string) error` — create an error wrapping the original error with additional details
- `IsAny(err error, errs ...error) bool` — error-chain check (whether the error belongs to one of the given set)
- Seamless integration with the standard library via `errors.Is` / `errors.As` (implements `Unwrap` and `Is`)
- `Factory`: bind a package name via `NewFactory(pkg string)` to produce `New(kind, op)`, `Wrap(kind, cause, op)`, and `WrapWithDetails(kind, cause, op, details)` methods

**Usage example**:

```go
import (
    "errors"

    "github.com/LouYuanbo1/go-webservice/errorx"
    "gorm.io/gorm"
)

// Predefined error kind
var ErrInternal = errors.New("internal error")

// Create an error
err := errorx.New("service", ErrInternal, "Method")

// Wrap the original error
err = errorx.Wrap("service", ErrInternal, cause, "Method")

// Wrap the original error with additional details
err = errorx.WrapWithDetails("service", ErrInternal, cause, "Method", "detailed error info")

// Factory: bind the package name, convenient for business packages
factory := errorx.NewFactory("service")
err = factory.New(ErrInternal, "Method")
err = factory.Wrap(ErrInternal, cause, "Method")

// Error checking
if errorx.IsAny(err, ErrInternal, gorm.ErrRecordNotFound) {
    // ...
}
```

### 10. singleflightx

**Purpose**: Provides single-flight functionality to prevent cache breakdown. A generic version offers type-safe concurrent request merging.

**Core interface**:
- `Do(key string, fn func() (any, error)) (any, error)` - execute a single-flight operation
- `DoEx(key string, fn func() (any, error)) (val any, fresh bool, err error)` - execute a single-flight operation, returning whether the result was freshly computed

**Generic version**:
- `TypedSingleFlight[T any]` - generic single-flight interface
- `NewTypedSingleFlight[T any]() TypedSingleFlight[T]` - create a generic single-flight instance
- `Do(key string, fn func() (T, error)) (T, error)` - execute a generic single-flight operation
- `DoEx(key string, fn func() (T, error)) (val T, fresh bool, err error)` - execute a generic single-flight operation, returning whether the result was freshly computed

**Features**:
- Concurrent request merging effectively prevents cache breakdown
- The generic version provides type-safe operations
- Supports reporting whether the result was freshly computed (fresh)
- Simple and easy-to-use API

**Usage example**:

```go
import (
    "github.com/LouYuanbo1/go-webservice/singleflightx"
)

// Create a single-flight instance
sf := singleflightx.NewSingleFlight()

// Execute a single-flight operation
result, err := sf.Do("key", func() (any, error) {
    // Perform an expensive operation, e.g. a database query
    return "result", nil
})
```

**Generic version usage example**:

```go
import (
    "github.com/LouYuanbo1/go-webservice/singleflightx"
)

// Define the result type
type User struct {
    ID   int64  `json:"id"`
    Name string `json:"name"`
    Age  int    `json:"age"`
}

// Create a generic single-flight instance
sf := singleflightx.NewTypedSingleFlight[User]()

// Execute a single-flight operation (generic version)
result, err := sf.Do("user:1", func() (User, error) {
    // Perform an expensive operation, e.g. a database query
    return User{ID: 1, Name: "John", Age: 30}, nil
})

// Execute a single-flight operation with extra info (generic version)
result, fresh, err := sf.DoEx("user:1", func() (User, error) {
    // Perform an expensive operation, e.g. a database query
    return User{ID: 1, Name: "John", Age: 30}, nil
})
// fresh indicates whether the result was freshly computed
```

### 11. breaker

**Purpose**: Implements the Google SRE adaptive circuit breaker pattern to protect services from cascading failures.

**Core interface**:
- `Do(ctx context.Context, req func(ctx context.Context) error) error` - execute a request
- `DoWithAcceptable(ctx context.Context, req func(ctx context.Context) error, acceptable func(err error) bool) error` - execute a request with a custom success predicate
- `DoWithFallback(ctx context.Context, req func(ctx context.Context) error, fallback func(err error) error) error` - execute a request with a fallback function
- `Allow() error` - admission check (combine with `MarkSuccess`/`MarkFailure` to implement Before/After interceptors)
- `MarkSuccess()` / `MarkFailure()` - manually record a request result
- `GetMetrics() (total, accepts int64, rate float64)` - get the current window metrics
- `Reset()` - manually reset the circuit breaker

**Constructor and configuration options**:
- `NewGoogleBreaker(opts ...Option) *GoogleBreaker` — create a Google SRE adaptive circuit breaker
- `WithK(k float64)` - K value of the Google SRE algorithm (default 1.5; the larger, the more sensitive)
- `WithProtection(p int)` - protected request count (default 5; ensures at least this many requests are admitted)
- `WithWindow(d time.Duration)` - sliding window duration (default 10s)
- `WithBuckets(b int)` - number of buckets (default 40)
- `WithName(name string)` - breaker name (for monitoring and logging)
- `WithRejectCallback(fn func())` - rejection callback (can be used for metrics/alerting)

**Features**:
- Based on the Google SRE adaptive circuit-breaking algorithm
- Context propagation support
- Custom fallback functions
- Before/After style admission (`Allow` + `MarkSuccess`/`MarkFailure`); antx is built on this
- Manual reset for operational intervention

**Usage example**:

```go
import (
    "context"
    "log"
    "time"

    "github.com/LouYuanbo1/go-webservice/breaker"
)

// Create a circuit breaker
b := breaker.NewGoogleBreaker(
    breaker.WithName("service-breaker"),
    breaker.WithProtection(100),
    breaker.WithK(2),
    breaker.WithWindow(10*time.Second),
    breaker.WithRejectCallback(func() {
        // Callback when the circuit breaker trips
        log.Println("circuit breaker tripped")
    }),
)

// Execute a request
err := b.Do(context.Background(), func(ctx context.Context) error {
    // Call an external service
    return callExternalService(ctx)
})

// Execute a request with fallback
err = b.DoWithFallback(context.Background(), func(ctx context.Context) error {
    return callExternalService(ctx)
}, func(err error) error {
    // Fallback logic
    return getFallbackData()
})
```

### 12. limiter

**Purpose**: A Redis-based token bucket rate limiter with a local fallback strategy.

**Core interface**:
- `Allow(ctx context.Context) bool` - allow a single request
- `AllowN(ctx context.Context, now time.Time, n int) bool` - allow n requests

**Features**:
- Distributed rate limiting based on Redis (atomic Lua script operations)
- Automatically switches to local limiting (golang.org/x/time/rate token bucket) when Redis fails
- Automatically switches back when Redis recovers
- Supports burst traffic

**Usage example**:

```go
import (
    "context"
    "net/http"

    "github.com/LouYuanbo1/go-webservice/limiter"
    "github.com/redis/go-redis/v9"
)

// Create a Redis client
redisClient := redis.NewClient(&redis.Options{
    Addr: "localhost:6379",
})

// Create the limiter (100 requests per second, burst of 200)
lim := limiter.NewTokenLimiter(100, 200, redisClient, "api:rate:limiter")

// Check whether the request is allowed
if lim.Allow(context.Background()) {
    // Handle the request
    handleRequest()
} else {
    // Return a rate-limited response
    http.Error(w, "too many requests", http.StatusTooManyRequests)
}
```

**Can be used as middleware to limit request frequency**:

```go
import (
    "net/http"

    "github.com/gin-gonic/gin"
    "github.com/LouYuanbo1/go-webservice/limiter"
    "github.com/redis/go-redis/v9"
)

func TokenLimiterMiddleware(limiter *limiter.TokenLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !limiter.Allow(c.Request.Context()) {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": "too many requests",
			})
			return // must return, otherwise execution continues in this function
		}
		c.Next() // pass to downstream middleware and handlers
	}
}

// Create a Redis client
redisClient := redis.NewClient(&redis.Options{
    Addr: "localhost:6379",
})

// Create the limiter (100 requests per second, burst of 200)
lim := limiter.NewTokenLimiter(100, 200, redisClient, "api:rate:limiter")
r := gin.Default()
r.GET("/", TokenLimiterMiddleware(lim), func(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"message": "Hello, World!",
	})
})
```

### 13. monitor

**Purpose**: Prometheus metrics monitoring middleware for collecting HTTP request metrics.

**Core interface**:
- `NewMetricsMiddleware(config MetricsConfig, reg prometheus.Registerer) (*MetricsMiddleware, error)` - create the middleware (a custom Registry can be passed)
- `Handler(next http.Handler) http.Handler` - HTTP middleware
- `Record(path string, statusCode int, duration float64)` - manually record metrics
- `AddCustomCallback(callback func(*RequestMetrics))` - add a custom callback

**Configuration**:
- `MetricsConfig{Namespace, Subsystem string, CustomCollectors []prometheus.Collector}` - namespace, subsystem, and custom metric collectors (when CustomCollectors is provided, the two default metrics are no longer auto-registered)
- `RequestMetrics{Path string, Status string, Duration float64, StatusCode int}` - callback payload

**Collected metrics**:
- `http_requests_total` - total requests (grouped by path and status code; labels: path, status)
- `http_request_duration_seconds` - request duration histogram (labels: path)

**Features**:
- Custom namespace and subsystem
- Custom metric collectors and custom Registry
- Custom callback handling
- Manual metric recording

**Usage example**:

```go
import (
    "log"
    "net/http"

    "github.com/LouYuanbo1/go-webservice/monitor"
    "github.com/prometheus/client_golang/prometheus"
    "github.com/prometheus/client_golang/prometheus/promhttp"
)

// Create the monitoring middleware
mw, err := monitor.NewMetricsMiddleware(monitor.MetricsConfig{
    Namespace: "myapp",
    Subsystem: "api",
}, nil)

// Add a custom callback
mw.AddCustomCallback(func(m *monitor.RequestMetrics) {
    // Custom processing logic
    log.Printf("Request: %s %s %.2fs", m.Path, m.Status, m.Duration)
})

// Register the Prometheus endpoint
http.Handle("/metrics", promhttp.Handler())

// Use the middleware
http.Handle("/api", mw.Handler(http.HandlerFunc(apiHandler)))
```

**Can be used as middleware to record request metrics**:

```go
import (
    "net/http"
    "time"

    "github.com/LouYuanbo1/go-webservice/monitor"
    "github.com/gin-gonic/gin"
    "github.com/prometheus/client_golang/prometheus"
)

func GinMetricsMiddleware(mw *monitor.MetricsMiddleware) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		duration := time.Since(start).Seconds()
		path := c.Request.URL.Path
		status := c.Writer.Status()

		mw.Record(path, status, duration)
	}
}

reg := prometheus.NewRegistry()

// Create the monitoring middleware
mw, err := monitor.NewMetricsMiddleware(monitor.MetricsConfig{
		Namespace: "ginadapter",
	}, reg)

r := gin.Default()
r.GET("/", GinMetricsMiddleware(mw), func(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"message": "Hello, World!",
	})
})
```

## 🛠️ Tech Stack

| Dependency | Purpose |
|------------|---------|
| github.com/skudra-go/ant | ant ORM (used with db/antx, dbcache/antc) |
| github.com/coocood/freecache | Local cache implementation |
| github.com/redis/go-redis/v9 | Redis client |
| gorm.io/gorm | ORM framework |
| github.com/rabbitmq/amqp091-go | RabbitMQ client (event/driver/rabbitmq event bus driver) |
| go.opentelemetry.io/otel | OpenTelemetry tracing (trace, gormx) |
| golang.org/x/time | Local limiter implementation (limiter fallback) |
| github.com/prometheus/client_golang | Prometheus metrics collection (monitor) |
| github.com/coder/websocket | WebSocket broadcast example (monitor/parser/ws) |
| github.com/gin-gonic/gin | Gin adapter examples (limiter, monitor) |
| github.com/LouYuanbo1/go-burn | Logging library (used in examples) |

## ✨ Highlights

1. **Go 1.27 generic methods**: Deeply refactored using Go 1.27's generic methods for a more elegant and type-safe API
2. **Modular design**: Each component is independently encapsulated and can be used separately
3. **Two-level cache strategy**: Index cache + primary-key cache + safe gap, balancing performance and consistency
4. **Full-chain circuit breaking**: GORM (gormx), ant ORM (antx), and the Redis cache driver embed a Google SRE circuit breaker; the cache layer reuses the circuit-breaking of the underlying DB and Redis to prevent avalanche
5. **Generic event bus**: Type-safe pub/sub with local bus and Redis/RabbitMQ distributed drivers
6. **Observability**: Prometheus metrics monitoring (monitor) and OpenTelemetry tracing (trace + gormx auto-instrumentation)
7. **Simple and easy to use**: Intuitive APIs that simplify common operations
8. **Flexible configuration**: Detailed configuration options for different scenarios
9. **Error handling**: A unified error handling mechanism that improves readability of error information
10. **Transaction support**: Both GORM and the ant ORM provide transaction passthrough to ensure data consistency

## 🤝 Contributing

Feel free to report issues or suggest improvements!

## 📄 License

This project is licensed under the MIT License. See the [LICENSE](LICENSE) file for details.

**Note**: This library is developed based on Go 1.27 and uses the generic methods introduced in Go 1.27. You need a Go 1.27 development version to compile and use this library.