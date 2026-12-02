package transport

import (
	"context"
	"errors"
	"sync/atomic"

	"github.com/reina0721/dokidoki/backend/kernel/operation"
)

type dispatchKey struct{}
type dispatchResult struct {
	matched atomic.Pointer[operation.Info]
	result  atomic.Uint32
	probe   atomic.Bool
}

// Result is a finite completion signal for the HTTP boundary. The values are
// stable; priority decides which signal an observer sees when layers disagree.
type Result uint32

const (
	Unclassified Result = iota
	Succeeded           // Report only when the completed use case explicitly confirmed success.
	BusinessFailure
	DependencyFailure
	ResponseWriteFailure
	RecoveredPanic
	Canceled
	TimedOut
	EncodingFailure
	Degraded // The use case completed with a documented fallback after a dependency failed.
)

// Failure projects a dependency error for observation without formatting it.
// A domain may explicitly mark a business rejection while retaining its cause.
func Failure(err error) (result Result) {
	if err == nil {
		return Unclassified
	}
	// Error implementations belong to the provider, including Is, As and Unwrap.
	defer func() {
		if recover() != nil {
			result = DependencyFailure
		}
	}()
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return TimedOut
	case errors.Is(err, context.Canceled):
		return Canceled
	}
	if rejection, ok := errors.AsType[interface {
		error
		BusinessRejected() bool
	}](err); ok && rejection.BusinessRejected() {
		return BusinessFailure
	}
	return DependencyFailure
}

func (r Result) priority() uint32 {
	switch r {
	case Succeeded:
		return 1
	case Degraded:
		return 2
	case BusinessFailure:
		return 3
	case DependencyFailure:
		return 4
	case Canceled:
		return 5
	case TimedOut:
		return 6
	case EncodingFailure:
		return 7
	case ResponseWriteFailure:
		return 8
	case RecoveredPanic:
		return 9
	default:
		return 0
	}
}

func ReportResult(ctx context.Context, value Result) {
	result, _ := ctx.Value(dispatchKey{}).(*dispatchResult)
	priority := value.priority()
	if result == nil || priority == 0 {
		return
	}
	for prev := result.result.Load(); Result(prev).priority() < priority; prev = result.result.Load() {
		if result.result.CompareAndSwap(prev, uint32(value)) {
			return
		}
	}
}

func MarkProbe(ctx context.Context) {
	if result, ok := ctx.Value(dispatchKey{}).(*dispatchResult); ok {
		result.probe.Store(true)
	}
}

func RequestResult(ctx context.Context) (Result, bool) {
	if result, ok := ctx.Value(dispatchKey{}).(*dispatchResult); ok {
		return Result(result.result.Load()), result.probe.Load()
	}
	return Unclassified, false
}

// BeginRequest opens a request-local slot for the identity of the handler that actually runs.
func BeginRequest(ctx context.Context, entry operation.Info) context.Context {
	return context.WithValue(operation.With(ctx, entry), dispatchKey{}, new(dispatchResult))
}

// Dispatch puts the declared operation on the handler context and publishes a value copy to outer layers.
func Dispatch(ctx context.Context, owner, name string) context.Context {
	info, _ := operation.From(ctx)
	info.Owner, info.Name = owner, name
	if result, ok := ctx.Value(dispatchKey{}).(*dispatchResult); ok {
		result.matched.Store(&info)
	}
	return operation.With(ctx, info)
}

// DispatchedOperation returns the declared identity published by Dispatch.
// A request entry or an operation annotation alone does not identify a matched route.
func DispatchedOperation(ctx context.Context) (operation.Info, bool) {
	if result, ok := ctx.Value(dispatchKey{}).(*dispatchResult); ok {
		if info := result.matched.Load(); info != nil {
			return *info, true
		}
	}
	return operation.Info{}, false
}

// CompletionContext preserves the observing layer's deadline and values while reporting the actual dispatch.
func CompletionContext(ctx context.Context) context.Context {
	if info, ok := DispatchedOperation(ctx); ok {
		return operation.With(ctx, info)
	}
	return ctx
}
