package gormx

import (
	"errors"

	"github.com/LouYuanbo1/go-webservice/errorx"
)

const (
	PkgName = "gormx"
)

var errf = errorx.NewFactory(PkgName)

// 预定义的 Sentinel 错误（用于 errors.Is 判断）
var (
	// 数据库连接错误
	ErrInvalidInitConfig  = errors.New("invalid init config")
	ErrDBConnection       = errors.New("database connection error")
	ErrExecutionSQLScript = errors.New("execution sql script error")
	//模型传入错误/过滤条件错误
	ErrInvalidModel  = errors.New("invalid model")
	ErrInvalidFilter = errors.New("invalid filter")
	// 数据库操作错误
	ErrNoRowsAffected = errors.New("no rows affected")
	ErrExecFailed     = errors.New("exec failed")
	ErrCreateFailed   = errors.New("create failed")
	ErrFirstFailed    = errors.New("first failed")
	ErrPluckFailed    = errors.New("pluck failed")
	ErrScanFailed     = errors.New("scan failed")
	ErrFindFailed     = errors.New("find failed")
	ErrCountFailed    = errors.New("count failed")
	ErrUpdateFailed   = errors.New("update failed")
	ErrUpdatesFailed  = errors.New("updates failed")
	ErrDeleteFailed   = errors.New("delete failed")
)

func NewError(kind error, op string) error {
	return errf.New(kind, op)
}

func Wrap(kind, cause error, op string) error {
	return errf.Wrap(kind, cause, op)
}

func WrapWithDetails(kind, cause error, op, details string) error {
	return errf.WrapWithDetails(kind, cause, op, details)
}
