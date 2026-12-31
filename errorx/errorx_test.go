package errorx

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

var (
	testErr     = errors.New("test error")
	testErr2    = errors.New("test error 2")
	testErr3    = errors.New("test error 3")
	testCause   = errors.New("test cause")
	testPkg     = "testpkg"
	testOp      = "testOp"
	testDetails = "test details"
)

func TestError_Error(t *testing.T) {
	tests := []struct {
		name string
		err  *Error
		want string
	}{
		{
			name: "full error with all fields",
			err: &Error{
				PkgName: testPkg,
				Kind:    testErr,
				Op:      testOp,
				Details: testDetails,
				Cause:   testCause,
			},
			want: "testpkg.testOp: test error | details=test details | cause=test cause",
		},
		{
			name: "error with kind but no op",
			err: &Error{
				PkgName: testPkg,
				Kind:    testErr,
			},
			want: "testpkg: test error",
		},
		{
			name: "error with kind and details",
			err: &Error{
				PkgName: testPkg,
				Kind:    testErr,
				Details: testDetails,
			},
			want: "testpkg: test error | details=test details",
		},
		{
			name: "error with kind and cause",
			err: &Error{
				PkgName: testPkg,
				Kind:    testErr,
				Cause:   testCause,
			},
			want: "testpkg: test error | cause=test cause",
		},
		{
			name: "error with kind, details and cause but no op",
			err: &Error{
				PkgName: testPkg,
				Kind:    testErr,
				Details: testDetails,
				Cause:   testCause,
			},
			want: "testpkg: test error | details=test details | cause=test cause",
		},
		{
			name: "error with nil kind and cause",
			err: &Error{
				PkgName: testPkg,
				Kind:    nil,
				Cause:   testCause,
			},
			want: "testpkg: unknown error (caused by: test cause)",
		},
		{
			name: "error with nil kind and nil cause",
			err: &Error{
				PkgName: testPkg,
				Kind:    nil,
			},
			want: "testpkg: unknown error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.err.Error())
		})
	}
}

func TestError_Unwrap(t *testing.T) {
	err := &Error{
		PkgName: testPkg,
		Kind:    testErr,
		Cause:   testCause,
	}

	assert.Equal(t, testCause, err.Unwrap())
	assert.True(t, errors.Is(err, testCause))
}

func TestError_Is(t *testing.T) {
	err := &Error{
		PkgName: testPkg,
		Kind:    testErr,
	}

	assert.True(t, err.Is(testErr))
	assert.False(t, err.Is(testErr2))
	assert.False(t, err.Is(testCause))
}

func TestIsAny(t *testing.T) {
	err := &Error{
		PkgName: testPkg,
		Kind:    testErr,
	}

	assert.True(t, IsAny(err, testErr))
	assert.True(t, IsAny(err, testErr, testErr2))
	assert.False(t, IsAny(err, testErr2, testErr3))
	assert.False(t, IsAny(err))
	assert.False(t, IsAny(nil, testErr))
}

func TestNew(t *testing.T) {
	err := New(testPkg, testErr, testOp)

	assert.NotNil(t, err)
	ex, ok := err.(*Error)
	assert.True(t, ok)
	assert.Equal(t, testPkg, ex.PkgName)
	assert.Equal(t, testErr, ex.Kind)
	assert.Equal(t, testOp, ex.Op)
	assert.Empty(t, ex.Details)
	assert.Nil(t, ex.Cause)
}

func TestWrap(t *testing.T) {
	err := Wrap(testPkg, testErr, testCause, testOp)

	assert.NotNil(t, err)
	ex, ok := err.(*Error)
	assert.True(t, ok)
	assert.Equal(t, testPkg, ex.PkgName)
	assert.Equal(t, testErr, ex.Kind)
	assert.Equal(t, testCause, ex.Cause)
	assert.Equal(t, testOp, ex.Op)
	assert.Empty(t, ex.Details)
}

func TestWrapWithDetails(t *testing.T) {
	err := WrapWithDetails(testPkg, testErr, testCause, testOp, testDetails)

	assert.NotNil(t, err)
	ex, ok := err.(*Error)
	assert.True(t, ok)
	assert.Equal(t, testPkg, ex.PkgName)
	assert.Equal(t, testErr, ex.Kind)
	assert.Equal(t, testCause, ex.Cause)
	assert.Equal(t, testOp, ex.Op)
	assert.Equal(t, testDetails, ex.Details)
}

func TestFactory_New(t *testing.T) {
	f := NewFactory(testPkg)
	err := f.New(testErr, testOp)

	assert.NotNil(t, err)
	ex, ok := err.(*Error)
	assert.True(t, ok)
	assert.Equal(t, testPkg, ex.PkgName)
	assert.Equal(t, testErr, ex.Kind)
	assert.Equal(t, testOp, ex.Op)
	assert.Empty(t, ex.Details)
	assert.Nil(t, ex.Cause)
}

func TestFactory_Wrap(t *testing.T) {
	f := NewFactory(testPkg)
	err := f.Wrap(testErr, testCause, testOp)

	assert.NotNil(t, err)
	ex, ok := err.(*Error)
	assert.True(t, ok)
	assert.Equal(t, testPkg, ex.PkgName)
	assert.Equal(t, testErr, ex.Kind)
	assert.Equal(t, testCause, ex.Cause)
	assert.Equal(t, testOp, ex.Op)
	assert.Empty(t, ex.Details)
}

func TestFactory_WrapWithDetails(t *testing.T) {
	f := NewFactory(testPkg)
	err := f.WrapWithDetails(testErr, testCause, testOp, testDetails)

	assert.NotNil(t, err)
	ex, ok := err.(*Error)
	assert.True(t, ok)
	assert.Equal(t, testPkg, ex.PkgName)
	assert.Equal(t, testErr, ex.Kind)
	assert.Equal(t, testCause, ex.Cause)
	assert.Equal(t, testOp, ex.Op)
	assert.Equal(t, testDetails, ex.Details)
}

func TestErrorsIsWithWrappedError(t *testing.T) {
	wrapped := New(testPkg, testErr, testOp)

	assert.True(t, errors.Is(wrapped, testErr))
	assert.False(t, errors.Is(wrapped, testErr2))
}
