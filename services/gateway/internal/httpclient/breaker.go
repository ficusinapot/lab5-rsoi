package httpclient

import (
	"context"
	"errors"
	"sync"
	"time"

	"lab2/gateway/internal/models/entities"

	"github.com/samber/oops"
)

type BreakerConfig struct {
	FailureThreshold int           `mapstructure:"failure_threshold"`
	ResetTimeout     time.Duration `mapstructure:"reset_timeout"`
}

type breakerState uint8

const (
	stateClosed breakerState = iota
	stateOpen
	stateHalfOpen
)

type Breaker struct {
	mu           sync.Mutex
	failures     []time.Time
	next         int
	currentState breakerState
	version      uint64
	resetTimeout time.Duration
	probing      bool
}

func NewBreaker(cfg BreakerConfig) *Breaker {
	return &Breaker{failures: make([]time.Time, cfg.FailureThreshold), resetTimeout: cfg.ResetTimeout}
}

func (b *Breaker) state() breakerState {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.currentState
}

func (b *Breaker) Allow() (func(error), error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.currentState == stateOpen {
		last := (b.next + len(b.failures) - 1) % len(b.failures)
		if time.Now().Before(b.failures[last].Add(b.resetTimeout)) {
			return nil, oops.Wrap(entities.ErrUpstreamUnavailable)
		}
		b.currentState = stateHalfOpen
		b.version++
	}
	if b.currentState == stateHalfOpen {
		if b.probing {
			return nil, oops.Wrap(entities.ErrUpstreamUnavailable)
		}
		b.probing = true
	}
	version := b.version
	var once sync.Once
	return func(err error) { once.Do(func() { b.complete(version, err) }) }, nil
}

func (b *Breaker) complete(version uint64, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if version != b.version {
		return
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		b.probing = false
		return
	}
	if err == nil {
		clear(b.failures)
		b.next = 0
		if b.currentState == stateHalfOpen {
			b.probing = false
			b.currentState = stateClosed
			b.version++
		}
		return
	}
	b.failures[b.next] = time.Now()
	b.next = (b.next + 1) % len(b.failures)
	if b.currentState != stateHalfOpen && b.failures[b.next].IsZero() {
		return
	}
	b.probing = false
	b.currentState = stateOpen
	b.version++
}

func Read[T any](
	ctx context.Context, b *Breaker, service error, call func() (T, error),
) (result T, err error) {
	if err = ctx.Err(); err != nil {
		return result, oops.Wrap(err)
	}
	done, err := b.Allow()
	if err != nil {
		return result, ServiceError(ctx, service, entities.ErrUpstreamUnavailable)
	}
	defer func() {
		switch {
		case ctx.Err() != nil:
			done(ctx.Err())
		case entities.Unavailable(ctx, err):
			done(entities.ErrUpstreamUnavailable)
		default:
			done(nil)
		}
	}()
	result, err = call()
	return result, ServiceError(ctx, service, err)
}

func ServiceError(ctx context.Context, service, err error) error {
	if entities.Unavailable(ctx, err) {
		return errors.Join(service, err)
	}
	return err
}
