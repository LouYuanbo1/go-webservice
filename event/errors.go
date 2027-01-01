package event

import (
	"errors"

	"github.com/LouYuanbo1/go-webservice/errorx"
)

const (
	PkgName = "event"
)

var errf = errorx.NewFactory(PkgName)

var (
	ErrConnectFailed   = errors.New("connect failed")
	ErrSubscribeFailed = errors.New("subscribe failed")
	ErrPublishFailed   = errors.New("publish failed")
	ErrClosed          = errors.New("bus closed")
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
