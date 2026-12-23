package service

import "context"

type qualityProbeContextKey struct{}

func isQualityObservation(ctx context.Context) bool {
	if isControlledExperiment(ctx) {
		return true
	}
	options, _ := pelicanTestOptionsFromContext(ctx)
	return options.observeOnly
}
