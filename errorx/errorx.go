package errorx

import (
	"errors"
	"fmt"
	"strings"
)

// 带上下文的错误类型
type Error struct {
	// 包名 Package Name
	PkgName string
	// 错误类型 Error Type ,预定义的 Kind 错误类型
	Kind error
	// 操作名称 Operation
	Op string
	// 详细信息 Details
	Details string
	// 原始错误 Original error (e.g. gorm.Error)
	Cause error
}

func (e *Error) Error() string {
	// 1. 防御性检查：避免 e.Sentinel 为 nil 时 Panic
	if e.Kind == nil {
		if e.Cause != nil {
			return fmt.Sprintf("%s: unknown error (caused by: %v)", e.PkgName, e.Cause)
		}
		return fmt.Sprintf("%s: unknown error", e.PkgName)
	}

	// 2. 构建动态前缀，尽量保留可用的上下文信息
	var prefix string
	switch {
	case e.Op != "":
		prefix = fmt.Sprintf("%s.%s", e.PkgName, e.Op)
	default:
		prefix = e.PkgName
	}

	// 3. 使用 strings.Builder 高效拼接
	var buf strings.Builder
	buf.Grow(len(prefix) + len(e.Kind.Error()) + 64) // 预分配足够空间

	buf.WriteString(prefix)
	buf.WriteString(": ")
	buf.WriteString(e.Kind.Error())

	// 4. 附加 Details（如果有）
	if e.Details != "" {
		buf.WriteString(" | details=")
		buf.WriteString(e.Details)
	}

	// 5. 附加 Cause（如果有）
	if e.Cause != nil {
		buf.WriteString(" | cause=")
		buf.WriteString(e.Cause.Error())
	}

	return buf.String()
}

func (e *Error) Unwrap() error {
	return e.Cause
}

func (e *Error) Is(target error) bool {
	return errors.Is(e.Kind, target)
}

func IsAny(err error, errs ...error) bool {
	for _, each := range errs {
		if errors.Is(err, each) {
			return true
		}
	}
	return false
}

// 错误构建函数
func New(pkgName string, kind error, op string) error {
	return &Error{
		PkgName: pkgName,
		Kind:    kind,
		Op:      op,
	}
}

func Wrap(pkgName string, kind, cause error, op string) error {
	return &Error{
		PkgName: pkgName,
		Kind:    kind,
		Op:      op,
		Cause:   cause,
	}
}

func WrapWithDetails(pkgName string, kind, cause error, op, details string) error {
	return &Error{
		PkgName: pkgName,
		Kind:    kind,
		Op:      op,
		Details: details,
		Cause:   cause,
	}
}

// Factory：绑定 pkg，适合业务包封装
type Factory struct {
	pkg string
}

func NewFactory(pkg string) *Factory {
	return &Factory{pkg: pkg}
}

func (f *Factory) New(kind error, op string) error {
	return New(f.pkg, kind, op)
}

func (f *Factory) Wrap(kind, cause error, op string) error {
	return Wrap(f.pkg, kind, cause, op)
}

func (f *Factory) WrapWithDetails(kind, cause error, op, details string) error {
	return WrapWithDetails(f.pkg, kind, cause, op, details)
}
