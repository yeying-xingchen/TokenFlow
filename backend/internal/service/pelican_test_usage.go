package service

import (
	"context"
	"math"

	"github.com/gin-gonic/gin"
)

type pelicanTestUsageKey struct{}

type pelicanTestUsageCollector struct {
	model    string
	requests []*pelicanTestUsage
}

type pelicanTestUsage struct {
	protocol    string
	model       string
	serviceTier string
	tokens      UsageTokens
	complete    bool
}

func startPelicanTestStream(c *gin.Context, protocol string) *pelicanTestUsage {
	if c.Request == nil {
		return nil
	}
	return startPelicanTestUsage(c.Request.Context(), protocol)
}

func startPelicanTestUsage(ctx context.Context, protocol string) *pelicanTestUsage {
	collector, _ := ctx.Value(pelicanTestUsageKey{}).(*pelicanTestUsageCollector)
	if collector == nil {
		return nil
	}
	u := &pelicanTestUsage{protocol: protocol, model: collector.model}
	collector.requests = append(collector.requests, u)
	return u
}

func (c *pelicanTestUsageCollector) cost(billing *BillingService, account *Account) (*float64, bool) {
	var total float64
	priced, incomplete := false, len(c.requests) == 0
	for _, u := range c.requests {
		if billing == nil {
			incomplete = true
			continue
		}
		cost, err := billing.CalculateCostWithServiceTier(u.model, u.tokens, 1, u.serviceTier)
		if err != nil || cost == nil {
			incomplete = true
			continue
		}
		multiplier := 1.0
		if account != nil && account.RateMultiplier != nil {
			multiplier = *account.RateMultiplier
		}
		amount := cost.TotalCost * multiplier
		if math.IsNaN(amount) || math.IsInf(amount, 0) || amount < 0 {
			incomplete = true
			continue
		}
		total += amount
		priced = true
		incomplete = incomplete || !u.complete
	}
	if !priced {
		return nil, true
	}
	return &total, incomplete
}
