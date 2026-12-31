# Go WebService

[中文](README.md) | [English](README.en.md) | Русский

Богатая библиотека обёрток для Go, предоставляющая набор практичных компонентов для разработки веб-сервисов. Библиотека глубоко переработана с использованием **generic-методов Go 1.27** для более элегантного и типобезопасного API. Цель — упростить типовые задачи веб-разработки и повысить эффективность и качество кода.

## 📁 Структура компонентов

| Компонент | Каталог | Описание |
|-----------|---------|----------|
| **antx** | `db/antx` | Промежуточное ПО Circuit Breaker для ant ORM (на базе нативных Interceptor'ов ant) |
| **antc** | `dbcache/antc` | Кэширующий слой для всей БД ant ORM (межтабличные операции + проброс транзакций) |
| **breaker** | `breaker/` | Адаптивный Circuit Breaker в стиле Google SRE с поддержкой fallback-функций |
| **cache** | `cache/` | Единый интерфейс кэша и generic-обёртка; локальный кэш и Redis |
| **dbcache** | `dbcache/` | Общая конфигурация кэширующего слоя (TTL, безопасный зазор, опции TTL) |
| **errorx** | `errorx/` | Утилиты обработки ошибок |
| **event** | `event/` | Generic-шина событий (локальный/распределённые драйверы: Local, Redis, RabbitMQ) |
| **gormc** | `dbcache/gormc` | Кэширующее подключение GORM (паттерн Cache-Aside) |
| **gormx** | `db/gormx` | Расширенная обёртка GORM (Circuit Breaker + generic + Trace) |
| **limiter** | `limiter/` | Ограничитель частоты запросов на Redis (token bucket) с локальным fallback |
| **monitor** | `monitor/` | Промежуточное ПО метрик Prometheus |
| **singleflightx** | `singleflightx/` | Утилита singleflight, предотвращающая «пробитие» кэша |
| **trace** | `trace/` | Трассировка OpenTelemetry |

## 🚀 Установка

```bash
go get github.com/LouYuanbo1/go-webservice
```

## 📦 Описание компонентов

### 1. dbcache

**Назначение**: общая конфигурация кэширующего слоя для `dbcache/antc` и `dbcache/gormc`. Включает TTL по умолчанию, «безопасный зазор» между кэшем индекса и кэшем первичного ключа, а также опции TTL.

```go
type Config struct {
    TTL                                time.Duration // TTL кэша по умолчанию
    CacheSafeGapBetweenIndexAndPrimary time.Duration // на сколько дольше живёт кэш первичного ключа относительно кэша индекса
}

type TTLOption func(*ttl)

func WithTTL(value time.Duration) TTLOption                // TTL для отдельного вызова
func BuildTTL(cfg *Config, opts ...TTLOption) time.Duration // вычисление TTL из конфигурации и опций
func SafeGap(cfg *Config) time.Duration                     // вычисление безопасного зазора
```

- `WithTTL` позволяет переопределить TTL по умолчанию для одного вызова.
- `SafeGap` гарантирует, что кэш первичного ключа истекает чуть позже кэша индекса — это исключает лишние обращения к БД, когда индекс ещё жив, а первичный ключ уже истёк.

### 2. cache

**Назначение**: единый интерфейс кэша и generic-обёртка. Драйверы: локальный кэш (на базе freecache) и Redis. Верхний `Client` использует generic-методы Go 1.27 для типобезопасного API.

```go
// Cache — интерфейс низкоуровневого кэша (реализуется драйверами)
type Cache interface {
    Set(ctx context.Context, key string, val any, ttl time.Duration) error
    Get(ctx context.Context, key string, val any) error
    Take(ctx context.Context, key string, val any,
        query func(val any) error, ttl time.Duration) error
    Del(ctx context.Context, keys ...string) error
}

// Client — generic-обёртка
type Client struct{ Cache }

func NewClient(cache Cache) *Client
```

**Основные методы (`Client`)**:
- `Set[T any](ctx, key string, val T, ttl time.Duration) error` — записать в кэш
- `Get[T any](ctx, key string, val *T) error` — прочитать из кэша
- `Take[T any](ctx, key string, val *T, query func(val *T) error, ttl time.Duration) error` — защита от «пробития» кэша (встроенный singleflight объединяет запросы на заполнение)
- `Del(ctx, keys ...string) error` — удалить из кэша
- `GetRawCache() Cache` — получить нижележащий интерфейс кэша

**Драйверы**:
- `cache/driver/local`: `local.Config{CacheSize}` → `local.NewLocalCache(config, singleflightx.SingleFlight)`, доступ к `freecache.Cache` через `GetLocalCache()`
- `cache/driver/redis`: `redis.Config{Host, Port, Password, DB, Protocol, UnstableResp3, EnableBreaker}` → `redis.Init(config, hooks...)` создаёт подключение, `redis.NewRedisCache(client, singleflightx.SingleFlight)` создаёт кэш; доступ к `*redis.Client` через `GetRedisClient()`

**Особенности**:
- Единый интерфейс кэша с поддержкой нескольких драйверов (Local/Redis)
- Generic `Client` с типобезопасным API
- `Take` интегрирован с singleflightx для защиты от «пробития» кэша (параллельные запросы объединяются, в источник идёт только один)
- Redis-драйвер может встраивать хук Circuit Breaker в стиле Google SRE (`EnableBreaker: true`) для защиты от лавины отказов

**Пример (локальный кэш)**:

```go
import (
    "context"
    "time"

    "github.com/LouYuanbo1/go-webservice/cache"
    "github.com/LouYuanbo1/go-webservice/cache/driver/local"
    "github.com/LouYuanbo1/go-webservice/singleflightx"
)

localConfig := &local.Config{
    CacheSize: 100 * 1024 * 1024,
}
cacher, err := local.NewLocalCache(localConfig, singleflightx.NewSingleFlight())
if err != nil {
    panic(err)
}

client := cache.NewClient(cacher)

// Запись в кэш (generic-метод)
err = client.Set(context.Background(), "user:1", User{ID: 1, Name: "John"}, time.Hour)

// Чтение из кэша (generic-метод)
var user User
err = client.Get(context.Background(), "user:1", &user)

// Использование Take для защиты от «пробития» кэша
var result User
err = client.Take(context.Background(), "user:1", &result, func(val *User) error {
    // Загрузка данных из БД
    *val = User{ID: 1, Name: "John"}
    return nil
}, time.Hour)
```

**Пример (Redis-драйвер)**:

```go
import (
    "github.com/LouYuanbo1/go-webservice/cache"
    "github.com/LouYuanbo1/go-webservice/cache/driver/redis"
    "github.com/LouYuanbo1/go-webservice/singleflightx"
)

redisConfig := &redis.Config{
    Host:          "localhost",
    Port:          6379,
    Password:      "",
    DB:            0,
    Protocol:      2,    // протокол RESP3 (обязателен для функций вроде векторного поиска)
    UnstableResp3: true, // включить поддержку RESP3
    EnableBreaker: true, // включить встроенный Circuit Breaker
}

// Создание Redis-клиента (при EnableBreaker автоматически подключается BreakerHook)
redisClient, err := redis.Init(redisConfig)
if err != nil {
    panic(err)
}

// Создание Redis-кэша
cacher := redis.NewRedisCache(redisClient, singleflightx.NewSingleFlight())

client := cache.NewClient(cacher)
```

### 3. antc

**Назначение**: кэширующий слой для **всей БД** ant ORM. Оборачивает пользовательскую структуру БД (со встроенным `ant.Context`); замыкания запросов и записи имеют доступ к любой таблице, что обеспечивает межтабличные операции и единую инвалидацию кэша. Транзакции пробрасываются в ant через интерфейс `Handle`.

```go
// Ограничение типового параметра: DB должен быть *T и реализовывать ant.Handle
// (указатель на бизнес-структуру со встроенным ant.Context удовлетворяет ограничению автоматически)
type DBCache[T any, DB interface {
    *T
    ant.Handle
}] struct{}

func NewDBCache[T any, DB interface { *T; ant.Handle }](db DB, c *cache.Client, cfg *dbcache.Config) *DBCache[T, DB]
```

**Основные методы**:
- `GetDB() DB` — вернуть нижележащий `*DB` для некэшируемых операций
- `GetCache[V any](ctx, key string, val *V) error` — прочитать кэш напрямую
- `SetCache(ctx, key string, val any, opts ...dbcache.TTLOption) error` — записать кэш напрямую
- `DelCache(ctx, key ...string) error` — удалить кэш
- `Exec(ctx, exec func(ctx, db DB) error, keys ...string) error` — после записи автоматически удалить связанные ключи кэша (межтаблично)
- `ExecNoCache(ctx, exec func(ctx, db DB) error) error` — запись без очистки кэша
- `Query[R any](ctx, key string, query func(ctx, db DB) (*R, error), opts ...dbcache.TTLOption) (*R, error)` — запрос одной строки с приоритетом кэша
- `QueryIndex[R any, ID comparable](ctx, key string, keyer func(primary ID) string, indexQuery func(ctx, db DB) (primaryKey ID, data *R, err error), primaryQuery func(ctx, db DB, primaryKey ID) (*R, error), opts ...dbcache.TTLOption) (*R, error)` — запрос с двухуровневым кэшем
- `QueryNoCache[R any](ctx, query func(ctx, db DB) (*R, error)) (*R, error)` — запрос напрямую из БД (без кэша)
- `QueryRowsNoCache[R any](ctx, query func(ctx, db DB) ([]*R, error)) ([]*R, error)` — запрос нескольких строк напрямую из БД (без кэша)
- `Transaction(ctx, fn func(tx *T) error, opts ...ant.TxOption) error` — транзакция; внутри используется `tx`

**Особенности**:

| Свойство | Описание |
|----------|----------|
| **Межтабличные операции** | Замыкания запросов/записи получают всю структуру БД и могут обращаться к любой `ant.Table` |
| **Единая инвалидация** | Один `Exec` может удалить сразу несколько связанных ключей кэша |
| **Двухуровневый кэш** | Кэш индекса + кэш первичного ключа + безопасный зазор — защита от «проникновения» в кэш и рассогласования |
| **Проброс транзакций** | Транзакции передаются в ant через `Handle`; commit/rollback управляются ant |

**Пример**:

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

// Пользовательская структура БД: встроенный ant.Context автоматически удовлетворяет ant.Handle
type AppDB struct {
    ant.Context
    Users ant.Table[User]
    Posts ant.Table[Post]
}

ctx := context.Background()
db, _ := ant.Open[AppDB](ctx, sqlite.Dialect, ":memory:")

redisClient, _ := redis.Init(&redis.Config{Host: "localhost", Port: 6379})
cacher := redis.NewRedisCache(redisClient, singleflightx.NewSingleFlight())
cacheClient := cache.NewClient(cacher)

cdb := antc.NewDBCache[AppDB, *AppDB](db, cacheClient, &dbcache.Config{
    TTL:                                20 * time.Second,
    CacheSafeGapBetweenIndexAndPrimary: 5 * time.Second,
})

// Запрос с приоритетом кэша (замыкание имеет доступ к любой таблице)
user, err := cdb.Query(ctx, "user:1", func(ctx context.Context, db *AppDB) (*User, error) {
    return db.Users.First(ctx, 1)
})

// Запись + автоматическое удаление кэша
err = cdb.Exec(ctx, func(ctx context.Context, db *AppDB) error {
    _, err := db.Users.Insert(ctx, &User{Name: "John"})
    return err
}, "user:1")

// Межтабличная транзакция: внутри используется tx
err = cdb.Transaction(ctx, func(tx *AppDB) error {
    _, err := tx.Users.Insert(ctx, &User{Name: "John"})
    return err
})
```

### 4. gormc

**Назначение**: кэширующий слой GORM, реализующий паттерн Cache-Aside поверх `gormx.DB` с использованием Redis. Переработан на generic-методах Go 1.27, предоставляет типобезопасный API кэширования.

**Основные методы**:
- `GetXDB() *gormx.DB` — вернуть нижележащий `*gormx.DB`
- `GetCache[T any](ctx, key string, val *T) error` — прочитать из кэша
- `SetCache(ctx, key string, val any, opts ...dbcache.TTLOption) error` — записать в кэш (с настраиваемым TTL)
- `DelCache(ctx, keys ...string) error` — удалить из кэша
- `Query[T any](ctx, key string, val *T, query func(ctx context.Context, db *gormx.DB, val *T) error, opts ...dbcache.TTLOption) error` — Cache-Through: при попадании возвращает из кэша, при промахе читает БД и заполняет кэш
- `QueryIndex[T any, ID comparable](ctx, key string, val *T, keyer func(primary ID) string, indexQuery func(ctx context.Context, db *gormx.DB, val *T) (primaryKey ID, err error), primaryQuery func(ctx context.Context, db *gormx.DB, val *T, primaryKey ID) error, opts ...dbcache.TTLOption) error` — двухуровневый кэш: кэш индекса → кэш первичного ключа → БД, решает проблему «проникновения» в кэш
- `Exec(ctx, exec func(ctx context.Context, db *gormx.DB) error, keys ...string) error` — выполнить запись в БД и автоматически удалить связанные ключи кэша
- `ExecNoCache(ctx, exec func(ctx context.Context, db *gormx.DB) error) error` — операция с БД без участия кэша
- `QueryNoCache[T any](ctx, val *T, query func(ctx context.Context, db *gormx.DB, val *T) error) error` — запрос напрямую из БД в обход кэша (одна запись)
- `QueryRowsNoCache[T any](ctx, val *[]T, query func(ctx context.Context, db *gormx.DB, val *[]T) error) error` — запрос напрямую из БД в обход кэша (несколько записей)
- `Transaction(ctx, fn func(tx *gormx.Executor) error) error` — транзакция; в колбэк передаётся `*gormx.Executor`

**Особенности**:
- Паттерн Cache-Aside с автоматическим управлением жизненным циклом кэша
- Двухуровневая стратегия кэширования (кэш индекса + кэш первичного ключа) с безопасным зазором против рассогласования данных
- Типобезопасный API на generic-методах Go 1.27
- Транзакции напрямую пробрасываются в `gormx.DB.Transaction`

**Пример**:

```go
import (
    "context"
    "fmt"
    "time"

    "github.com/LouYuanbo1/go-webservice/cache"
    "github.com/LouYuanbo1/go-webservice/cache/driver/redis"
    "github.com/LouYuanbo1/go-webservice/db/gormx"
    "github.com/LouYuanbo1/go-webservice/dbcache"
    "github.com/LouYuanbo1/go-webservice/dbcache/gormc"
    "github.com/LouYuanbo1/go-webservice/singleflightx"
)

redisClient, _ := redis.Init(&redis.Config{Host: "localhost", Port: 6379})
cacher := redis.NewRedisCache(redisClient, singleflightx.NewSingleFlight())
cacheClient := cache.NewClient(cacher)

// Кэширующая БД (gormx.DB оборачивает *gorm.DB)
cacheDB := gormc.NewDBCache(gormx.NewDB(db), cacheClient, &dbcache.Config{
    TTL:                                20 * time.Second,
    CacheSafeGapBetweenIndexAndPrimary: 5 * time.Second,
})

// Cache-Through: первый Miss читает БД и заполняет кэш, последующие Hit возвращают из кэша
var user User
err := cacheDB.Query(context.Background(), "user:1", &user,
    func(ctx context.Context, db *gormx.DB, val *User) error {
        return db.First(ctx, val, 1)
    },
)

// Запись + автоматическое удаление кэша
err = cacheDB.Exec(context.Background(),
    func(ctx context.Context, db *gormx.DB) error {
        return db.Model(&User{}).Where("id = ?", 1).Update(ctx, "name", "Updated")
    },
    "user:1",
)

// Двухуровневый запрос (индекс → первичный ключ → БД)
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

// Транзакция
err = cacheDB.Transaction(context.Background(), func(tx *gormx.Executor) error {
    var u User
    if err := tx.First(context.Background(), &u, 1); err != nil {
        return err
    }
    return tx.Model(&User{}).Where("id = ?", u.ID).Update(context.Background(), "age", 100)
})
```

### 5. gormx

**Назначение**: расширенная обёртка GORM, добавляющая к нативному цепочечному API **защиту Circuit Breaker**, **generic-типобезопасность** и **трассировку OpenTelemetry**. Стиль API соответствует GORM, порог входа минимален.

**Архитектура**:

```
DB {
    exec *Executor        // хранится напрямую; цепочечные методы возвращают новый DB
    brk  breaker.Breaker  // все терминальные методы защищены Circuit Breaker
    acceptable func(error) bool
}
```

- **Цепочечные методы** (`Build`, `Model`, `Table`, `Raw`, `Clauses`, `Select`, `Where`, `StructFilter`, `MapFilter`, `Order`, `OrderByColumn`, `OrderBy`, `Joins`, `InnerJoins`, `Limit`, `Offset`, `Unscoped`, `Omit`, `Group`, `Having`) — возвращают новый `*DB`, поведение совпадает с GORM.
- **Терминальные методы** (`Exec`, `Create`, `CreateInBatches`, `First`, `Find`, `FindInBatches`, `Count`, `Update`, `Updates`, `UpdatesByStruct`, `UpdatesByMap`, `Delete`, `DeleteByStruct`, `DeleteByMap`, `Pluck`, `Scan`) — выполняют SQL; результат оборачивается Circuit Breaker через `DoWithAcceptable`.
- **Транзакции** `Transaction(ctx, fn func(tx *Executor) error)` — открывают транзакцию, в колбэк передаётся `*Executor`.

**Три ключевые особенности**:

| Свойство | Описание |
|----------|----------|
| **Circuit Breaker** | Все терминальные методы автоматически проходят через `DoWithAcceptable`: при сбоях БД срабатывает быстрое предохранительное отключение |
| **Generic-типобезопасность** | Благодаря generic-методам Go 1.27 `Create`, `Find` и др. напрямую ограничены `PointerModel[T]`, ошибки типов исключены на этапе компиляции |
| **Интеграция с Trace** | Каждая SQL-операция автоматически создаёт span OpenTelemetry; `gorm.ErrRecordNotFound` считается успешным статусом |

**Опции**:
- `WithBreaker(brk breaker.Breaker)` — пользовательский Circuit Breaker
- `WithAcceptable(acc func(err error) bool)` — пользовательский белый список ошибок (по умолчанию игнорируются `gorm.ErrRecordNotFound` и `gorm.ErrInvalidTransaction`)

**Пример**:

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

// 1. Базовое использование: без пользовательского Circuit Breaker (используется стандартный)
db, _ := gorm.Open(...)
xdb := gormx.NewDB(db)

// Цепочечный запрос
var users []User
err := xdb.Where("age > ?", 20).Order("id DESC").Limit(10).Find(context.Background(), &users)

// Создание
user := &User{Name: "John", Age: 30}
err = xdb.Create(context.Background(), user)

// Пакетное создание
batch := []*User{{Name: "A", Age: 20}, {Name: "B", Age: 21}}
err = xdb.CreateInBatches(context.Background(), &batch, 100)

// Агрегация
var count int64
err = xdb.Model(&User{}).Where("age > ?", 18).Count(context.Background(), &count)

// Транзакция
err = xdb.Transaction(context.Background(), func(tx *gormx.Executor) error {
    var u User
    if err := tx.First(context.Background(), &u, 1); err != nil {
        return err
    }
    return tx.Model(&User{}).Where("id = ?", u.ID).Update(context.Background(), "age", 100)
})

// 2. Подключение пользовательского Circuit Breaker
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

// Далее все операции Create/Find/Update/Delete автоматически защищены Circuit Breaker
err = xdb.Create(context.Background(), user)
```

### 6. antx

**Назначение**: расширенная обёртка ant ORM, устанавливающая **защиту Circuit Breaker** для всего Context на базе нативных **Interceptor'ов** ant. Благодаря архитектуре ant (все запросы выполняются через `state.exec`) не требуется оборачивать `ant.Context` или `ant.Table[T]` — перехватывается каждый SQL, выполняемый любым Session, производным от этого Context (методы Table, цепочки Query, SaveChanges, Raw, транзакции).

**Основные API**:
- `WithBreaker(opts ...breaker.Option) ant.Option` — подключение Circuit Breaker без настройки; Circuit Breaker создаётся один раз при `ant.Open`
- `WithCustomBreaker(brk breaker.Breaker, acceptable func(error) bool) ant.Option` — пользовательский Circuit Breaker и функция определения успешности
- `DefaultAcceptable(err error) bool` — стандартная проверка успешности (принимает `nil`, `sql.ErrNoRows`, `sql.ErrTxDone`)

**Особенности**:

| Свойство | Описание |
|----------|----------|
| **Без вторжения** | Не требует обёртки или наследования типов ant: структура `ant.Context` + `ant.Table[T]` используется как есть |
| **Общий на уровне Context** | Circuit Breaker создаётся один раз при `ant.Open` и разделяется всеми Session, статистика отказов накапливается между запросами |
| **Полный охват** | В `Before` (до обращения к БД) выполняется проверка допуска, при разомкнутом Circuit Breaker запрос отклоняется сразу; в `After` реальный результат фиксируется в окне |

**Пример**:

```go
import (
    "context"

    "github.com/LouYuanbo1/go-webservice/breaker"
    "github.com/LouYuanbo1/go-webservice/db/antx"
    "github.com/skudra-go/ant"
    "github.com/skudra-go/ant/dialect/sqlite"
)

// Бизнес-структура остаётся без изменений
type AppDB struct {
    ant.Context
    Users ant.Table[User]
    Posts ant.Table[Post]
}

// 1. Базовое использование: без настройки, стандартный Circuit Breaker
ctx := context.Background()
db, _ := ant.Open[AppDB](ctx, sqlite.Dialect, dsn, antx.WithBreaker())

// 2. Подключение собственного Circuit Breaker
brk := breaker.NewGoogleBreaker(
    breaker.WithName("ant-db-breaker"),
    breaker.WithProtection(100),
    breaker.WithK(2),
    breaker.WithWindow(10*time.Second),
)
db, _ = ant.Open[AppDB](ctx, sqlite.Dialect, dsn, antx.WithCustomBreaker(brk, nil))

// Далее все табличные операции этого Context и производных Session защищены Circuit Breaker
user, err := db.Users.First(ctx)
```

### 7. event

**Назначение**: generic-шина событий. Предоставляет типобезопасные generic-обёртки `Subscribe`/`Publish` (`TypedBus`), локальную шину в процессе (`LocalBus`) и распределённые драйверы (Redis Pub/Sub, RabbitMQ topic exchange), а также встроенный JSON-кодек.

**Архитектура**:

```
Объект события T
   │  TypedBus — generic-обёртка (кодирование + вывод темы + фильтрация)
   ▼
Интерфейс Bus (транспорт байтовых полезных нагрузок)
   ├── event/driver/redis    (Redis Pub/Sub, сообщения не сохраняются)
   └── event/driver/rabbitmq (RabbitMQ topic exchange, эксклюзивная временная очередь)

LocalBus (доставка структур внутри процесса, без сериализации, не реализует Bus)
```

**Основной интерфейс**:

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

**Generic-обёртка (TypedBus)**:
- `NewTypedBus(raw Bus, opts ...Option) *TypedBus` — создать поверх любого драйвера `Bus`
- `Subscribe[T any](handler func(ctx context.Context, event T) error, opts ...Option) (Subscription, error)` — подписка на события типа T
- `Publish[T any](ctx context.Context, event T, opts ...Option) error` — публикация события типа T
- `Shutdown(ctx context.Context) error` — закрыть шину

**Опции событий**:
- `WithTopic(topic string)` — пользовательская тема (по умолчанию `event.<имя типа>`)
- `WithFilter[T any](fn func(event T) bool)` — фильтр подписки: события, для которых возвращается false, игнорируются
- `WithCodec(c Codec)` — пользовательский кодек (по умолчанию `JSONCodec`)

**Локальная шина (LocalBus)**:
- `NewLocalBus() *LocalBus` — шина событий в процессе, доставляет структуры напрямую без сериализации
- `Subscribe[T any](handler, opts...) LocalSub` — возвращает локальную подписку с возможностью отмены

**Распределённые драйверы**:
- `event/driver/redis.NewBus(&redis.Config{Host, Port, Password, DB})` — Redis Pub/Sub; сообщения не сохраняются и доставляются нескольким подписчикам параллельно
- `event/driver/rabbitmq.NewBus(&rabbitmq.Config{Username, Password, Host, Port, VHost, Exchange})` — RabbitMQ topic exchange; Exchange по умолчанию `event.bus`, каждая подписка получает эксклюзивную временную очередь с автоудалением (непостоянную); одновременно на одну тему допускается только один подписчик; при ошибке в handler сообщение возвращается в очередь

**Пример**:

```go
import (
    "context"
    "log"

    "github.com/LouYuanbo1/go-webservice/event"
    "github.com/LouYuanbo1/go-webservice/event/driver/redis" // или rabbitmq
)

type OrderCreated struct {
    OrderID uint64
    UserID  uint64
}

// Создание распределённого драйвера (здесь Redis)
bus, err := redis.NewBus(&redis.Config{Host: "localhost", Port: 6379})
if err != nil {
    panic(err)
}

// Generic-обёртка
tb := event.NewTypedBus(bus)

// Подписка: тема выводится автоматически — event.OrderCreated
sub, err := tb.Subscribe(func(ctx context.Context, e OrderCreated) error {
    log.Printf("order %d created by user %d", e.OrderID, e.UserID)
    return nil
})
if err != nil {
    panic(err)
}
defer sub.Unsubscribe()

// Публикация
err = tb.Publish(context.Background(), OrderCreated{OrderID: 1, UserID: 42})
```

**Пример локальной шины**:

```go
bus := event.NewLocalBus() // шина событий в процессе, структуры доставляются напрямую

unsub := bus.Subscribe(func(ctx context.Context, e OrderCreated) error {
    // Структура приходит напрямую, без сериализации
    return nil
})

err := bus.Publish(context.Background(), OrderCreated{OrderID: 2, UserID: 7})
```

### 8. trace

**Назначение**: трассировка OpenTelemetry. Предоставляет инициализацию `TracerProvider` и вспомогательный метод восстановления Tracer из Context; в `gormx` встроена автоматическая инструментация.

**Основные API**:
- `NewTracerProvider() (*sdkTrace.TracerProvider, error)` — создаёт TracerProvider с экспортом в stdout (пакетный экспорт, таймаут пакета 1s, сэмплирование всех запросов) и регистрирует его как глобальный Provider
- `TracerFromContext(ctx context.Context) oteltrace.Tracer` — восстанавливает Tracer соответствующего Provider из Span в Context (при отсутствии активного Span возвращается глобальный Tracer)
- `TraceName = "go-webservice"` — имя Tracer по умолчанию

**Пример**:

```go
import (
    "context"

    "github.com/LouYuanbo1/go-webservice/trace"
)

// Инициализация Tracer Provider (обычно при запуске приложения)
tp, err := trace.NewTracerProvider()
if err != nil {
    panic(err)
}
defer tp.Shutdown(context.Background())

// В бизнес-коде: получить Tracer и создать Span
tracer := trace.TracerFromContext(ctx)
ctx, span := tracer.Start(ctx, "business.op")
defer span.End()

// Примечание: каждая SQL-операция db/gormx также автоматически создаёт span gormx.*
```

### 9. errorx

**Назначение**: единый механизм обработки ошибок, повышающий читаемость и отслеживаемость информации об ошибках.

```go
// Error — ошибка с контекстной информацией
type Error struct {
    PkgName string // имя пакета
    Kind    error  // предопределённый тип ошибки (sentinel error)
    Op      string // имя операции
    Details string // подробная информация
    Cause   error  // исходная ошибка (поддерживает Unwrap)
}
```

**Основные функции**:
- `New(pkgName string, kind error, op string) error` — создать ошибку с контекстом
- `Wrap(pkgName string, kind, cause error, op string) error` — создать ошибку с исходной причиной (`cause`)
- `WrapWithDetails(pkgName string, kind, cause error, op, details string) error` — создать ошибку с исходной причиной и подробностями
- `IsAny(err error, errs ...error) bool` — проверка по цепочке ошибок (принадлежит ли ошибка одному из заданных значений)
- Бесшовная интеграция со стандартной библиотекой через `errors.Is` / `errors.As` (реализованы `Unwrap` и `Is`)
- `Factory`: `NewFactory(pkg string)` привязывает имя пакета и предоставляет методы `New(kind, op)`, `Wrap(kind, cause, op)`, `WrapWithDetails(kind, cause, op, details)`

**Пример**:

```go
import (
    "errors"

    "github.com/LouYuanbo1/go-webservice/errorx"
    "gorm.io/gorm"
)

// Предопределённый тип ошибки
var ErrInternal = errors.New("internal error")

// Создание ошибки
err := errorx.New("service", ErrInternal, "Method")

// Оборачивание исходной ошибки
err = errorx.Wrap("service", ErrInternal, cause, "Method")

// Оборачивание исходной ошибки с подробностями
err = errorx.WrapWithDetails("service", ErrInternal, cause, "Method", "подробная информация об ошибке")

// Factory: привязка имени пакета, удобно для бизнес-пакетов
factory := errorx.NewFactory("service")
err = factory.New(ErrInternal, "Method")
err = factory.Wrap(ErrInternal, cause, "Method")

// Проверка ошибки
if errorx.IsAny(err, ErrInternal, gorm.ErrRecordNotFound) {
    // ...
}
```

### 10. singleflightx

**Назначение**: singleflight для предотвращения «пробития» кэша. Поддерживает generic-версию с типобезопасным объединением параллельных запросов.

**Основные API**:
- `Do(key string, fn func() (any, error)) (any, error)` — выполнить операцию singleflight
- `DoEx(key string, fn func() (any, error)) (val any, fresh bool, err error)` — выполнить операцию singleflight и вернуть, является ли результат новым вычислением

**Generic-версия**:
- `TypedSingleFlight[T any]` — generic-интерфейс singleflight
- `NewTypedSingleFlight[T any]() TypedSingleFlight[T]` — создать generic-экземпляр
- `Do(key string, fn func() (T, error)) (T, error)` — выполнить generic-операцию singleflight
- `DoEx(key string, fn func() (T, error)) (val T, fresh bool, err error)` — выполнить generic-операцию singleflight с признаком нового вычисления

**Особенности**:
- Объединение параллельных запросов эффективно предотвращает «пробитие» кэша
- Generic-версия обеспечивает типобезопасность
- Поддержка признака `fresh` — является ли результат новым вычислением
- Простой и удобный API

**Пример**:

```go
import (
    "github.com/LouYuanbo1/go-webservice/singleflightx"
)

// Создание экземпляра
sf := singleflightx.NewSingleFlight()

// Выполнение операции singleflight
result, err := sf.Do("key", func() (any, error) {
    // Длительная операция, например запрос к БД
    return "result", nil
})
```

**Пример generic-версии**:

```go
import (
    "github.com/LouYuanbo1/go-webservice/singleflightx"
)

type User struct {
    ID   int64  `json:"id"`
    Name string `json:"name"`
    Age  int    `json:"age"`
}

// Создание generic-экземпляра
sf := singleflightx.NewTypedSingleFlight[User]()

// Операция singleflight (generic-версия)
result, err := sf.Do("user:1", func() (User, error) {
    // Длительная операция, например запрос к БД
    return User{ID: 1, Name: "John", Age: 30}, nil
})

// Операция singleflight с дополнительной информацией (generic-версия)
result, fresh, err := sf.DoEx("user:1", func() (User, error) {
    // Длительная операция, например запрос к БД
    return User{ID: 1, Name: "John", Age: 30}, nil
})
// fresh показывает, является ли результат новым вычислением
```

### 11. breaker

**Назначение**: адаптивный Circuit Breaker в стиле Google SRE для защиты сервисов от каскадных отказов.

**Основные API**:
- `Do(ctx context.Context, req func(ctx context.Context) error) error` — выполнить запрос
- `DoWithAcceptable(ctx context.Context, req func(ctx context.Context) error, acceptable func(err error) bool) error` — выполнить запрос с пользовательским определением успешности
- `DoWithFallback(ctx context.Context, req func(ctx context.Context) error, fallback func(err error) error) error` — выполнить запрос с fallback-функцией
- `Allow() error` — проверка допуска (в паре с `MarkSuccess`/`MarkFailure` для Before/After-перехватчиков)
- `MarkSuccess()` / `MarkFailure()` — ручная фиксация результата запроса
- `GetMetrics() (total, accepts int64, rate float64)` — метрики текущего окна
- `Reset()` — ручной сброс Circuit Breaker

**Конструктор и опции**:
- `NewGoogleBreaker(opts ...Option) *GoogleBreaker` — создать адаптивный Circuit Breaker Google SRE
- `WithK(k float64)` — коэффициент K алгоритма Google SRE (по умолчанию 1.5; больше — чувствительнее)
- `WithProtection(p int)` — число защитных запросов (по умолчанию 5: как минимум столько запросов пропускается)
- `WithWindow(d time.Duration)` — длительность скользящего окна (по умолчанию 10s)
- `WithBuckets(b int)` — число корзин (по умолчанию 40)
- `WithName(name string)` — имя Circuit Breaker (для мониторинга и логов)
- `WithRejectCallback(fn func())` — callback отклонения (для метрик/алертов)

**Особенности**:
- Основан на адаптивном алгоритме Circuit Breaker Google SRE
- Поддержка распространения Context
- Поддержка пользовательской fallback-функции
- Before/After-допуск (`Allow` + `MarkSuccess`/`MarkFailure`) — на нём построен antx
- Ручной сброс (вмешательство эксплуатации)

**Пример**:

```go
import (
    "context"
    "log"
    "time"

    "github.com/LouYuanbo1/go-webservice/breaker"
)

b := breaker.NewGoogleBreaker(
    breaker.WithName("service-breaker"),
    breaker.WithProtection(100),
    breaker.WithK(2),
    breaker.WithWindow(10*time.Second),
    breaker.WithRejectCallback(func() {
        // Callback при срабатывании Circuit Breaker
        log.Println("circuit breaker tripped")
    }),
)

// Выполнение запроса
err := b.Do(context.Background(), func(ctx context.Context) error {
    // Вызов внешнего сервиса
    return callExternalService(ctx)
})

// Выполнение запроса с fallback
err = b.DoWithFallback(context.Background(), func(ctx context.Context) error {
    return callExternalService(ctx)
}, func(err error) error {
    // Логика деградации
    return getFallbackData()
})
```

### 12. limiter

**Назначение**: ограничитель частоты запросов на Redis (token bucket) с локальной стратегией деградации.

**Основные API**:
- `Allow(ctx context.Context) bool` — разрешить один запрос
- `AllowN(ctx context.Context, now time.Time, n int) bool` — разрешить n запросов

**Особенности**:
- Распределённое ограничение на Redis (атомарные операции через Lua-скрипт)
- При сбое Redis автоматически переключается на локальное ограничение (token bucket из `golang.org/x/time/rate`)
- Автоматически обнаруживает восстановление Redis и переключается обратно
- Поддержка всплесков трафика (burst)

**Пример**:

```go
import (
    "context"
    "net/http"

    "github.com/LouYuanbo1/go-webservice/limiter"
    "github.com/redis/go-redis/v9"
)

redisClient := redis.NewClient(&redis.Options{
    Addr: "localhost:6379",
})

// 100 запросов в секунду, burst 200
lim := limiter.NewTokenLimiter(100, 200, redisClient, "api:rate:limiter")

if lim.Allow(context.Background()) {
    // Обработка запроса
    handleRequest()
} else {
    // Ответ с ограничением частоты
    http.Error(w, "too many requests", http.StatusTooManyRequests)
}
```

**Использование в качестве middleware**:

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
			return // обязательно return, иначе выполнение продолжится дальше в этой функции
		}
		c.Next() // пропустить к следующим middleware и handler
	}
}

redisClient := redis.NewClient(&redis.Options{
    Addr: "localhost:6379",
})

lim := limiter.NewTokenLimiter(100, 200, redisClient, "api:rate:limiter")
r := gin.Default()
r.GET("/", TokenLimiterMiddleware(lim), func(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"message": "Hello, World!",
	})
})
```

### 13. monitor

**Назначение**: промежуточное ПО метрик Prometheus для сбора метрик HTTP-запросов.

**Основные API**:
- `NewMetricsMiddleware(config MetricsConfig, reg prometheus.Registerer) (*MetricsMiddleware, error)` — создать middleware (можно передать собственный Registry)
- `Handler(next http.Handler) http.Handler` — HTTP middleware
- `Record(path string, statusCode int, duration float64)` — ручная запись метрик
- `AddCustomCallback(callback func(*RequestMetrics))` — добавить пользовательский callback

**Конфигурация**:
- `MetricsConfig{Namespace, Subsystem string, CustomCollectors []prometheus.Collector}` — namespace, subsystem и пользовательские коллекторы метрик (при передаче CustomCollectors две стандартные метрики больше не регистрируются автоматически)
- `RequestMetrics{Path string, Status string, Duration float64, StatusCode int}` — полезная нагрузка callback

**Собираемые метрики**:
- `http_requests_total` — общее число запросов (в разрезе пути и статуса; labels: path, status)
- `http_request_duration_seconds` — гистограмма длительности запросов (labels: path)

**Особенности**:
- Пользовательские namespace и subsystem
- Пользовательские коллекторы метрик и собственный Registry
- Пользовательские callback-обработчики
- Ручная запись метрик

**Пример**:

```go
import (
    "log"
    "net/http"

    "github.com/LouYuanbo1/go-webservice/monitor"
    "github.com/prometheus/client_golang/prometheus"
    "github.com/prometheus/client_golang/prometheus/promhttp"
)

mw, err := monitor.NewMetricsMiddleware(monitor.MetricsConfig{
    Namespace: "myapp",
    Subsystem: "api",
}, nil)

mw.AddCustomCallback(func(m *monitor.RequestMetrics) {
    // Пользовательская логика обработки
    log.Printf("Request: %s %s %.2fs", m.Path, m.Status, m.Duration)
})

// Регистрация эндпоинта Prometheus
http.Handle("/metrics", promhttp.Handler())

// Использование middleware
http.Handle("/api", mw.Handler(http.HandlerFunc(apiHandler)))
```

**Использование с Gin**:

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

## 🛠️ Технологический стек

| Зависимость | Назначение |
|-------------|------------|
| github.com/skudra-go/ant | ant ORM (используется в db/antx и dbcache/antc) |
| github.com/coocood/freecache | Реализация локального кэша |
| github.com/redis/go-redis/v9 | Клиент Redis |
| gorm.io/gorm | ORM-фреймворк |
| github.com/rabbitmq/amqp091-go | Клиент RabbitMQ (драйвер шины событий event/driver/rabbitmq) |
| go.opentelemetry.io/otel | Трассировка OpenTelemetry (trace, gormx) |
| golang.org/x/time | Локальный ограничитель частоты (деградация limiter) |
| github.com/prometheus/client_golang | Сбор метрик Prometheus (monitor) |
| github.com/coder/websocket | Пример WebSocket-трансляции (monitor/parser/ws) |
| github.com/gin-gonic/gin | Примеры адаптации для Gin (limiter, monitor) |
| github.com/LouYuanbo1/go-burn | Библиотека логирования (используется в примерах) |

## ✨ Ключевые особенности

1. **Generic-методы Go 1.27**: глубокая переработка на основе generic-методов Go 1.27 для более элегантного и типобезопасного API
2. **Модульная архитектура**: каждый компонент независим и может использоваться отдельно
3. **Двухуровневый кэш**: кэш индекса + кэш первичного ключа + безопасный зазор — баланс производительности и согласованности
4. **Сквозная защита Circuit Breaker**: GORM (gormx), ant ORM (antx) и Redis-драйвер кэша имеют встроенный Circuit Breaker Google SRE; кэширующий слой переиспользует защиту нижележащих БД и Redis, предотвращая лавину отказов
5. **Generic-шина событий**: типобезопасная публикация/подписка с локальной шиной и распределёнными драйверами Redis/RabbitMQ
6. **Наблюдаемость**: метрики Prometheus (monitor) и трассировка OpenTelemetry (trace + автоматическая инструментация gormx)
7. **Простота использования**: интуитивный API, упрощающий типовые операции
8. **Гибкая конфигурация**: подробные параметры настройки для разных сценариев
9. **Обработка ошибок**: единый механизм обработки ошибок, повышающий читаемость информации
10. **Поддержка транзакций**: и GORM, и ant ORM обеспечивают проброс транзакций для согласованности данных

## 🤝 Участие в разработке

Сообщения об ошибках и предложения приветствуются!

## 📄 Лицензия

Проект распространяется по лицензии MIT. Подробности — в файле [LICENSE](LICENSE).

**Примечание**: библиотека разработана на базе Go 1.27 и использует generic-методы, появившиеся в Go 1.27. Для компиляции и использования библиотеки требуется версия Go 1.27.