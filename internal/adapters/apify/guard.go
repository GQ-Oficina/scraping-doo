package apify

import (
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/gqsoftware/scrappy-doo/internal/domain"
)

// GuardConfig enforces spending, concurrency, and cooldown safeguards across
// Apify runs in the same process.
type GuardConfig struct {
	MonthlyBudgetCents int
	MaxRunCents        int
	Cooldown           time.Duration
	Now                func() time.Time
}

// RunGuard prevents duplicate concurrent runs, enforces per-account/provider
// cooldowns, and tracks monthly reserved spend in Asia/Jerusalem calendar months.
type RunGuard struct {
	cfg GuardConfig
	loc *time.Location

	mu           sync.Mutex
	month        string
	reservedCent int
	active       map[string]bool
	lastFinished map[string]time.Time
}

// NewRunGuard builds a thread-safe RunGuard with safe defaults.
func NewRunGuard(cfg GuardConfig) *RunGuard {
	if cfg.MonthlyBudgetCents <= 0 {
		cfg.MonthlyBudgetCents = 2500
	}
	if cfg.MaxRunCents <= 0 {
		cfg.MaxRunCents = 36
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	loc, err := time.LoadLocation("Asia/Jerusalem")
	if err != nil {
		loc = time.UTC
	}
	return &RunGuard{
		cfg:          cfg,
		loc:          loc,
		active:       make(map[string]bool),
		lastFinished: make(map[string]time.Time),
	}
}

// Check validates whether a run for accountID+provider is currently allowed
// without reserving budget or marking the run active.
func (g *RunGuard) Check(accountID, provider string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.checkLocked(guardKey(accountID, provider), g.cfg.Now())
}

// Acquire atomically reserves MaxRunCents and marks accountID+provider active.
// Callers must invoke the returned release function with the actual spend in USD
// (pass negative or zero when actual cost is unavailable so the reservation stays conservative).
func (g *RunGuard) Acquire(accountID, provider string) (func(actualUSD float64), error) {
	key := guardKey(accountID, provider)
	now := g.cfg.Now()

	g.mu.Lock()
	if err := g.checkLocked(key, now); err != nil {
		g.mu.Unlock()
		return nil, err
	}
	g.active[key] = true
	reserved := g.cfg.MaxRunCents
	g.reservedCent += reserved
	runMonth := g.month
	g.mu.Unlock()

	var once sync.Once
	return func(actualUSD float64) {
		once.Do(func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			delete(g.active, key)
			finished := g.cfg.Now()
			g.lastFinished[key] = finished
			g.rollMonthLocked(finished)
			if g.month == runMonth && actualUSD > 0 {
				actualCents := int(math.Ceil(actualUSD * 100))
				g.reservedCent += actualCents - reserved
				if g.reservedCent < 0 {
					g.reservedCent = 0
				}
			}
		})
	}, nil
}

// ReservedCents returns the currently reserved spend in the active month.
func (g *RunGuard) ReservedCents() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.rollMonthLocked(g.cfg.Now())
	return g.reservedCent
}

func (g *RunGuard) checkLocked(key string, now time.Time) error {
	g.rollMonthLocked(now)
	if g.active[key] {
		return fmt.Errorf("%w: run already active for %s", domain.ErrCooldownActive, key)
	}
	if g.cfg.Cooldown > 0 {
		if last, ok := g.lastFinished[key]; ok {
			remaining := g.cfg.Cooldown - now.Sub(last)
			if remaining > 0 {
				return fmt.Errorf("%w: cooldown active (%s remaining)", domain.ErrCooldownActive, remaining.Round(time.Second))
			}
		}
	}
	if g.reservedCent+g.cfg.MaxRunCents > g.cfg.MonthlyBudgetCents {
		return fmt.Errorf("%w: monthly budget cap reached (%d/%d cents)", domain.ErrBudgetExceeded, g.reservedCent, g.cfg.MonthlyBudgetCents)
	}
	return nil
}

func (g *RunGuard) rollMonthLocked(now time.Time) {
	current := now.In(g.loc).Format("2006-01")
	if g.month != current {
		g.month = current
		g.reservedCent = 0
	}
}

func guardKey(accountID, provider string) string {
	return accountID + ":" + provider
}
