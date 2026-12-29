package ratelimiter

import (
	"math"
	"sync"
	"time"
)

type limiterKey struct {
	clientID string
	endpoint string
}

type limiterState struct {
	accepted []time.Time

	wholeTokens  int
	partialToken float64
	lastRefill   time.Time
}

type RateLimiter struct {
	strategy      string
	mutex         sync.Mutex
	state         map[limiterKey]limiterState
	totalAllowed  int64
	totalRejected int64
}

func NewRateLimiter(strategy string) *RateLimiter {
	if strategy != "policy_a" && strategy != "policy_b" {
		panic("unknown strategy: " + strategy)
	}
	return &RateLimiter{strategy: strategy, state: make(map[limiterKey]limiterState)}
}

func (limiter *RateLimiter) Check(clientID, endpoint string, limit int, windowMs int64, capacity int, refillRate float64) Decision {
	limiter.mutex.Lock()
	defer limiter.mutex.Unlock()

	now := time.Now()
	key := limiterKey{clientID: clientID, endpoint: endpoint}
	state := limiter.state[key]
	var result Decision
	if limiter.strategy == "policy_a" {
		result = state.policyA(now, limit, windowMs)
	} else {
		result = state.policyB(now, capacity, refillRate)
	}
	limiter.state[key] = state

	if result.Allowed {
		limiter.totalAllowed++
	} else {
		limiter.totalRejected++
	}
	return result
}

func (state *limiterState) policyA(now time.Time, limit int, windowMs int64) Decision {
	for len(state.accepted) > 0 && now.Sub(state.accepted[0]).Milliseconds() >= windowMs {
		state.accepted = state.accepted[1:]
	}

	decision := Decision{Allowed: len(state.accepted) < limit}
	if decision.Allowed {
		state.accepted = append(state.accepted, now)
		decision.Remaining = limit - len(state.accepted)
	}

	age := now.Sub(state.accepted[0])
	decision.ResetAfterMs = windowMs - age.Milliseconds()
	// Subtract the partial millisecond too so the remaining time rounds down.
	if age%time.Millisecond != 0 {
		decision.ResetAfterMs--
	}
	return decision
}

func (state *limiterState) policyB(now time.Time, capacity int, refillRate float64) Decision {
	elapsed := now.Sub(state.lastRefill)
	if state.lastRefill.IsZero() || state.wholeTokens >= capacity {
		state.wholeTokens = capacity
		state.partialToken = 0
	} else if elapsed > 0 {
		// Keep whole tokens exact even for capacities beyond float64's integer precision.
		whole, fraction := math.Modf(state.partialToken + elapsed.Seconds()*refillRate)
		if whole >= float64(math.MaxInt) || int(whole) >= capacity-state.wholeTokens {
			state.wholeTokens = capacity
			state.partialToken = 0
		} else {
			state.wholeTokens += int(whole)
			state.partialToken = fraction
		}
	}
	state.lastRefill = now

	if state.wholeTokens > 0 {
		state.wholeTokens--
		return Decision{Allowed: true, Remaining: state.wholeTokens}
	}
	if refillRate == 0 {
		return Decision{}
	}
	delayMs := (1 - state.partialToken) / refillRate * 1000
	if delayMs >= float64(math.MaxInt64) {
		return Decision{ResetAfterMs: math.MaxInt64}
	}
	return Decision{ResetAfterMs: int64(delayMs)}
}

func (limiter *RateLimiter) Stats() Stats {
	limiter.mutex.Lock()
	defer limiter.mutex.Unlock()
	return Stats{limiter.strategy, limiter.totalAllowed, limiter.totalRejected, len(limiter.state)}
}
