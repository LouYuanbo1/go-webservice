package rabbitmq

import (
	"errors"

	"github.com/LouYuanbo1/go-webservice/errorx"
)

const (
	PkgName = "rabbitmq"
)

var errf = errorx.NewFactory(PkgName)

// 预定义的 Sentinel 错误（用于 errors.Is 判断）
var (
	ErrConnectFailed         = errors.New("connect failed")
	ErrChannelFailed         = errors.New("channel failed")
	ErrExchangeDeclareFailed = errors.New("exchange declare failed")
	ErrQueueDeclareFailed    = errors.New("queue declare failed")
	ErrQueueBindFailed       = errors.New("queue bind failed")
	ErrConsumeFailed         = errors.New("consume failed")
	ErrPublishFailed         = errors.New("publish failed")
	ErrClosed                = errors.New("bus closed")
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
