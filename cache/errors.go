package cache

import (
	"errors"

	"github.com/LouYuanbo1/go-webservice/errorx"
)

const (
	PkgName = "cache"
)

var errf = errorx.NewFactory(PkgName)

var (
	WarnSetCacheFailed = errors.New("set cache failed")
)

var (
	ErrInit          = errors.New("init error")
	ErrJsonMarshal   = errors.New("json marshal error")
	ErrJsonUnmarshal = errors.New("json unmarshal error")
	ErrExpire        = errors.New("expire error")
	ErrSet           = errors.New("set error")
	ErrGet           = errors.New("get error")
	ErrDel           = errors.New("del error")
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
