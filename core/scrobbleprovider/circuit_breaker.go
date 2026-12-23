package scrobbleprovider

import (
	"errors"
	"time"
)

// CircuitState 表示单个上报端熔断器的运行状态。
type CircuitState string

const (
	// CircuitClosed 表示链路正常，所有请求均放行。
	CircuitClosed CircuitState = "closed"
	// CircuitOpen 表示熔断开启，冷却期内短路跳过所有非关键请求并直接转入 Outbox。
	CircuitOpen CircuitState = "open"
	// CircuitHalfOpen 表示冷却期结束，放行 1 次试探请求以判断服务是否恢复。
	CircuitHalfOpen CircuitState = "half_open"

	defaultCircuitFailureThreshold = 3
	defaultCircuitCooldown         = 3 * time.Minute
)

// ErrCircuitOpen 表示目标上报端当前处于熔断开启状态。
var ErrCircuitOpen = errors.New("scrobble provider 熔断开启")

type providerCircuitBreaker struct {
	state               CircuitState
	consecutiveFailures int
	failureThreshold    int
	cooldown            time.Duration
	openUntil           time.Time
}

func newProviderCircuitBreaker() *providerCircuitBreaker {
	return &providerCircuitBreaker{
		state:            CircuitClosed,
		failureThreshold: defaultCircuitFailureThreshold,
		cooldown:         defaultCircuitCooldown,
	}
}

func (cb *providerCircuitBreaker) allow(now time.Time) bool {
	if cb == nil {
		return true
	}
	switch cb.state {
	case CircuitOpen:
		if now.Before(cb.openUntil) {
			return false
		}
		cb.state = CircuitHalfOpen
		return true
	case CircuitHalfOpen:
		return false
	default:
		return true
	}
}

func (cb *providerCircuitBreaker) isOpen(now time.Time) bool {
	if cb == nil {
		return false
	}
	return cb.state == CircuitOpen && now.Before(cb.openUntil)
}

func (cb *providerCircuitBreaker) recordSuccess() {
	if cb == nil {
		return
	}
	cb.state = CircuitClosed
	cb.consecutiveFailures = 0
	cb.openUntil = time.Time{}
}

// reset 手动复位熔断器至闭合状态并清零连续失败计数。
func (cb *providerCircuitBreaker) reset() {
	cb.recordSuccess()
}

func (cb *providerCircuitBreaker) recordFailure(now time.Time) {
	if cb == nil {
		return
	}
	cb.consecutiveFailures++
	if cb.state == CircuitHalfOpen || cb.consecutiveFailures >= cb.failureThreshold {
		cb.state = CircuitOpen
		cb.openUntil = now.Add(cb.cooldown)
	}
}

func (cb *providerCircuitBreaker) snapshot(now time.Time) (CircuitState, *time.Time) {
	if cb == nil {
		return CircuitClosed, nil
	}
	if cb.state == CircuitOpen && !now.Before(cb.openUntil) {
		return CircuitHalfOpen, nil
	}
	if cb.state == CircuitOpen && !cb.openUntil.IsZero() {
		t := cb.openUntil
		return cb.state, &t
	}
	if cb.state == "" {
		return CircuitClosed, nil
	}
	return cb.state, nil
}
