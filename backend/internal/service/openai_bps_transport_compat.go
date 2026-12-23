package service

import (
	"context"
	"errors"
	"net/http"
)

func (s *OpenAIGatewayService) doPriorityObservedHTTP(req *http.Request, proxy string, account *Account) (result *http.Response, resultErr error) {
	if account.RequireInitialProxy() {
		if err := account.ValidateInitialProxy(); err != nil {
			return nil, err
		}
		if account.Proxy != nil {
			proxy = account.Proxy.URL()
		}
	}
	if route, ok := openAIRequestProxyFromContext(req.Context(), account.ID); ok {
		if !account.OpenAIRequestProxyEnabled() {
			return nil, errors.New("account binding changed")
		}
		if _, err := ValidateOpenAIRequestProxyEgress(req.Context(), account.ID, proxy); err != nil {
			return nil, err
		}
		var err error
		req, err = route.bind(req)
		if err != nil {
			return nil, err
		}
		defer func() {
			route.complete(req.Context(), result, resultErr, nil)
		}()
	}
	if err := s.fenceAuthConnectionEgress(req.Context(), req, account); err != nil {
		return nil, err
	}
	return s.httpUpstream.Do(req, proxy, account.ID, account.Concurrency)
}

func (s *RateLimitService) observeQualityResponse(_ context.Context, _ *Account, _ *http.Response, _ error) {
}

func (s *RateLimitService) observeQualityStatus(_ context.Context, _ *Account, _ int) {
}

func (s *RateLimitService) maybeDisableOpenAISchedulingOn429(ctx context.Context, _ *Account, _ int, _ http.Header) (context.Context, error) {
	return ctx, nil
}

func (s *RateLimitService) maybeRotateOpenAITOTPOn429(ctx context.Context, _ *Account, _ int) context.Context {
	return ctx
}

func markPriorityAttemptFailure(_ context.Context) {
}
