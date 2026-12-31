package breaker

import (
	"errors"

	"github.com/LouYuanbo1/go-webservice/errorx"
) // ========== 错误定义 ==========

const (
	PkgName = "breaker"
)

// 包内单例 Factory，绑定 pkg 为 "breaker"
var errf = errorx.NewFactory(PkgName)

var (
	ErrServiceUnavailable = errors.New("breaker: service unavailable")
	ErrRejected           = errors.New("breaker: request rejected")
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
