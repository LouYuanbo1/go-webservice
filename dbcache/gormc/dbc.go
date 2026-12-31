package gormc

import (
	"context"

	"github.com/LouYuanbo1/go-webservice/cache"
	"github.com/LouYuanbo1/go-webservice/db/gormx"
	"github.com/LouYuanbo1/go-webservice/dbcache"
)

type DBCache struct {
	db    *gormx.DB
	cache *cache.Client
	cfg   *dbcache.Config
}

func NewDBCache(db *gormx.DB, c *cache.Client, cfg *dbcache.Config) *DBCache {
	return &DBCache{
		db:    db,
		cache: c,
		cfg:   cfg,
	}
}

func (dbc *DBCache) GetXDB() *gormx.DB {
	return dbc.db
}

func (dbc *DBCache) GetCache[T any](ctx context.Context, key string, val *T) error {
	return dbc.cache.Get(ctx, key, val)
}

func (dbc *DBCache) SetCache(ctx context.Context, key string, val any, opts ...dbcache.TTLOption) error {
	return dbc.cache.Set(ctx, key, val, dbcache.BuildTTL(dbc.cfg, opts...))
}

func (dbc *DBCache) DelCache(ctx context.Context, key ...string) error {
	return dbc.cache.Del(ctx, key...)
}

func (dbc *DBCache) Exec(ctx context.Context, exec func(ctx context.Context, db *gormx.DB) error, keys ...string) error {
	err := exec(ctx, dbc.db)
	if err != nil {
		return err
	}
	return dbc.cache.Del(ctx, keys...)
}

func (dbc *DBCache) ExecNoCache(ctx context.Context, exec func(ctx context.Context, db *gormx.DB) error) error {
	return exec(ctx, dbc.db)
}

func (dbc *DBCache) Query[T any](
	ctx context.Context,
	key string,
	val *T,
	query func(ctx context.Context, db *gormx.DB, val *T) error,
	opts ...dbcache.TTLOption,
) error {
	return dbc.cache.Take(ctx, key, val, func(cachedVal *T) error {
		return query(ctx, dbc.db, cachedVal)
	}, dbcache.BuildTTL(dbc.cfg, opts...))
}

func (dbc *DBCache) QueryIndex[T any, ID comparable](
	ctx context.Context,
	key string, // 索引缓存键
	val *T, // 最终数据的存放指针
	keyer func(primary ID) string, // 根据主键生成主键缓存键
	indexQuery func(ctx context.Context, db *gormx.DB, val *T) (primaryKey ID, err error), // 通过索引查主键
	primaryQuery func(ctx context.Context, db *gormx.DB, val *T, primaryKey ID) error, // 通过主键查数据
	opts ...dbcache.TTLOption,
) error {
	var primaryKey ID
	var foundPrimaryKeyFromDB bool // 标记是否从数据库直接获取了数据

	// 1. 尝试获取索引缓存（存储主键）
	if err := dbc.cache.Take(ctx, key, &primaryKey,
		func(cachedVal *ID) error { // cachedVal 实际上是 *ID
			// 从数据库通过索引获取主键，并填充完整数据到 val
			pk, err := indexQuery(ctx, dbc.db, val)
			if err != nil {
				return err
			}
			primaryKey = pk
			// 将主键写入索引缓存（让 Take 自动写入）
			// cachedVal 类型为 *ID，需解引用赋值
			*cachedVal = primaryKey
			foundPrimaryKeyFromDB = true
			// 手动将完整数据写入主键缓存，过期时间略长于索引缓存
			return dbc.cache.Set(ctx, keyer(primaryKey), val,
				dbcache.BuildTTL(dbc.cfg, opts...)+dbcache.SafeGap(dbc.cfg))
		},
		dbcache.BuildTTL(dbc.cfg, opts...),
	); err != nil {
		return err
	}

	// 2. 如果已经从数据库获取了数据（索引缓存未命中），直接返回
	if foundPrimaryKeyFromDB {
		return nil
	}

	// 3. 索引缓存命中，得到 primaryKey，现在通过主键缓存获取完整数据
	return dbc.cache.Take(ctx, keyer(primaryKey), val, func(v *T) error {
		// 主键缓存未命中时，通过数据库查询并填充
		return primaryQuery(ctx, dbc.db, v, primaryKey)
	}, dbcache.BuildTTL(dbc.cfg, opts...))
}

func (dbc *DBCache) QueryNoCache[T any](ctx context.Context, val *T, query func(ctx context.Context, db *gormx.DB, val *T) error) error {
	return query(ctx, dbc.db, val)
}

func (dbc *DBCache) QueryRowsNoCache[T any](ctx context.Context, val *[]T, query func(ctx context.Context, db *gormx.DB, val *[]T) error) error {
	return query(ctx, dbc.db, val)
}

func (dbc *DBCache) Transaction(ctx context.Context, fn func(tx *gormx.Executor) error) error {
	return dbc.db.Transaction(ctx, fn)
}
