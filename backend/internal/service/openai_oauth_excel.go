package service

import (
	"context"
	"net/http"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
)

func (s *OpenAIOAuthService) GenerateAuthURLWithProxyURL(ctx context.Context, proxyURL, redirectURI, platform string, oauthClient ...string) (*OpenAIAuthURLResult, error) {
	return s.generateAuthURLWithProxyURL(ctx, proxyURL, false, redirectURI, platform, oauthClient...)
}

func (s *OpenAIOAuthService) generateAuthURLWithProxyURL(_ context.Context, proxyURL string, requestProxy bool, redirectURI, platform string, oauthClient ...string) (*OpenAIAuthURLResult, error) {
	profile := "codex"
	if len(oauthClient) > 0 && strings.TrimSpace(oauthClient[0]) != "" {
		profile = strings.TrimSpace(oauthClient[0])
	}
	if profile != "codex" && profile != "excel" {
		return nil, infraerrors.New(http.StatusBadRequest, "OPENAI_OAUTH_INVALID_CLIENT", "unsupported OAuth client")
	}
	if profile == "excel" && redirectURI != "" && redirectURI != openai.ExcelRedirectURI {
		return nil, infraerrors.New(http.StatusBadRequest, "OPENAI_OAUTH_INVALID_REDIRECT", "Excel OAuth requires the official callback URI")
	}
	state, err := openai.GenerateState()
	if err != nil {
		return nil, err
	}
	verifier, err := openai.GenerateCodeVerifier()
	if err != nil {
		return nil, err
	}
	sessionID, err := openai.GenerateSessionID()
	if err != nil {
		return nil, err
	}
	if redirectURI == "" {
		redirectURI = openai.DefaultRedirectURI
	}
	normalizedPlatform := normalizeOpenAIOAuthPlatform(platform)
	clientID, _ := openai.OAuthClientConfigByPlatform(normalizedPlatform)
	if profile == "excel" {
		clientID = openai.ExcelClientID
		redirectURI = openai.ExcelRedirectURI
		state = "bps." + state + ".PC"
	}
	s.sessionStore.Set(sessionID, &openai.OAuthSession{
		State: state, CodeVerifier: verifier, ClientID: clientID, RedirectURI: redirectURI,
		ProxyURL: strings.TrimSpace(proxyURL), RequestProxy: requestProxy, CreatedAt: time.Now(),
	})
	authURL := openai.BuildAuthorizationURLForPlatform(state, openai.GenerateCodeChallenge(verifier), redirectURI, normalizedPlatform)
	if profile == "excel" {
		authURL = openai.BuildExcelAuthorizationURL(state, openai.GenerateCodeChallenge(verifier))
	}
	return &OpenAIAuthURLResult{AuthURL: authURL, SessionID: sessionID}, nil
}
