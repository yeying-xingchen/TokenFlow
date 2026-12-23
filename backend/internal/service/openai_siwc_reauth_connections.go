package service

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/url"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/google/uuid"
)

func (s *OpenAIOAuthReauthService) readSIWCGrant(ctx context.Context, id int64) (string, *siwcGrant, error) {
	repo, err := s.siwcRepository()
	if err != nil {
		return "", nil, err
	}
	ciphertext, err := repo.GetSIWCCredentials(ctx, id)
	if err != nil {
		return "", nil, errors.New("failed to read SIWC credentials")
	}
	if ciphertext == "" {
		return "", nil, nil
	}
	plain, err := s.encryptor.Decrypt(ciphertext)
	if err != nil {
		return "", nil, errors.New("failed to decrypt SIWC credentials")
	}
	var grant siwcGrant
	if json.Unmarshal([]byte(plain), &grant) != nil || grant.ClientID == "" || grant.Subject == "" {
		return "", nil, errors.New("invalid saved SIWC credentials")
	}
	return ciphertext, &grant, nil
}

func (s *OpenAIOAuthReauthService) BeginSIWCAuthorization(ctx context.Context, id int64) (*OpenAIAuthURLResult, error) {
	account, err := s.accountFor(ctx, id)
	if err != nil {
		return nil, err
	}
	var proxy string
	if account.OpenAIRequestProxyEnabled() {
		proxy, err = resolveOpenAIMaintenanceProxy(ctx, account, s.oauth.proxyRepo)
	} else {
		proxy, err = s.reauthProxyURL(ctx, account.ProxyID)
	}
	if err != nil {
		return nil, err
	}
	return s.beginSIWCAuthorization(ctx, account, proxy)
}

func (s *OpenAIOAuthReauthService) beginSIWCAuthorization(ctx context.Context, account *Account, proxy string) (*OpenAIAuthURLResult, error) {
	repo, err := s.siwcRepository()
	if err != nil {
		return nil, err
	}
	host, previous, err := repo.SIWCRegistration(ctx, account.ID, "urn:uuid:"+uuid.NewString())
	if err != nil {
		return nil, errors.New("failed to prepare SIWC host registration")
	}
	clientID, hint := "", ""
	if previous != "" {
		plain, decryptErr := s.encryptor.Decrypt(previous)
		if decryptErr != nil {
			return nil, errors.New("failed to decrypt SIWC registration")
		}
		var grant siwcGrant
		if json.Unmarshal([]byte(plain), &grant) != nil {
			return nil, errors.New("invalid SIWC registration")
		}
		clientID, hint = grant.ClientID, grant.IDToken
	}
	state, err := openai.GenerateState()
	if err != nil {
		return nil, err
	}
	verifier, err := openai.GenerateCodeVerifier()
	if err != nil {
		return nil, err
	}
	nonce, err := openai.GenerateState()
	if err != nil {
		return nil, err
	}
	sessionID, err := openai.GenerateSessionID()
	if err != nil {
		return nil, err
	}
	err = s.setSIWCSession(ctx, sessionID, &openai.OAuthSession{State: state, CodeVerifier: verifier, ClientID: clientID, ProxyURL: proxy,
		RedirectURI: openai.SIWCRedirectURI, CreatedAt: time.Now(), SIWCAccountID: account.ID, SIWCNonce: nonce, SIWCHostID: host,
		SIWCPreviousGrant: previous, SIWCExpectedCredentials: account.Credentials})
	if err != nil {
		return nil, err
	}
	return &OpenAIAuthURLResult{SessionID: sessionID, AuthURL: openai.BuildSIWCAuthorizationURL(state, openai.GenerateCodeChallenge(verifier), nonce, host, clientID, hint, account.GetCredential("email"))}, nil
}

func (s *OpenAIOAuthReauthService) CompleteSIWCAuthorization(ctx context.Context, id int64, sessionID, callback string, task *OpenAIOAuthReauthTaskRecord) error {
	repo, err := s.siwcRepository()
	if err != nil {
		return err
	}
	session, ok := s.readSIWCSession(ctx, sessionID, false)
	if !ok || session.SIWCAccountID != id || session.ConnectionID != "" {
		return infraerrors.BadRequest("OPENAI_SIWC_SESSION_INVALID", "SIWC session expired or belongs to another account")
	}
	if len(callback) > maxOpenAIOAuthReauthURL {
		return infraerrors.BadRequest("OPENAI_SIWC_CALLBACK_INVALID", "Invalid SIWC callback")
	}
	u, err := url.Parse(callback)
	if err != nil || u.Scheme != "http" || u.Host != "127.0.0.1:1455" || u.Path != "/auth/callback" || u.RawPath != "" || u.User != nil || u.Fragment != "" {
		return infraerrors.BadRequest("OPENAI_SIWC_CALLBACK_INVALID", "Invalid SIWC callback")
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return infraerrors.BadRequest("OPENAI_SIWC_CALLBACK_INVALID", "Invalid SIWC callback")
	}
	for _, key := range []string{"state", "code", "client_id", "error"} {
		if len(q[key]) > 1 {
			return infraerrors.BadRequest("OPENAI_SIWC_CALLBACK_INVALID", "Duplicate OAuth callback parameter")
		}
	}
	if subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(session.State)) != 1 {
		return infraerrors.BadRequest("OPENAI_SIWC_STATE_INVALID", "Invalid SIWC state")
	}
	if q.Get("error") != "" {
		s.deleteSIWCSession(ctx, sessionID)
		return infraerrors.BadRequest("OPENAI_SIWC_CONSENT_REQUIRED", "SIWC authorization was declined or requires user interaction")
	}
	clientID := q.Get("client_id")
	if session.ClientID != "" {
		if clientID != "" && clientID != session.ClientID {
			return infraerrors.BadRequest("OPENAI_SIWC_CLIENT_MISMATCH", "SIWC client changed")
		}
		clientID = session.ClientID
	}
	if clientID == "" || clientID == openai.SIWCDynamicClientID || q.Get("code") == "" {
		return infraerrors.BadRequest("OPENAI_SIWC_REGISTRATION_INCOMPLETE", "SIWC callback requires code and issued client ID")
	}
	account, err := s.accountFor(ctx, id)
	if err != nil {
		return err
	}
	if account.OpenAIRequestProxyEnabled() {
		// Keep the authorization attempt's exit fixed, but require that the
		// saved exit is still an available member of the current selection.
		if _, err = resolveOpenAIMaintenanceProxy(ctx, account, s.oauth.proxyRepo, session.ProxyURL); err != nil {
			return err
		}
	}
	// Consume before exchanging; failed exchanges need a fresh authorization.
	consumed, valid := s.readSIWCSession(ctx, sessionID, true)
	if !valid || consumed.State != session.State || consumed.SIWCAccountID != id {
		return infraerrors.Conflict("OPENAI_SIWC_SESSION_CONSUMED", "SIWC session was already used")
	}
	client, ok := s.oauth.oauthClient.(openAISIWCTokenClient)
	if !ok {
		return errors.New("SIWC token client is unavailable")
	}
	exchangeCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	token, identity, err := client.SIWCToken(exchangeCtx, url.Values{"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {q.Get("code")}, "code_verifier": {session.CodeVerifier}, "redirect_uri": {session.RedirectURI}}, session.ProxyURL, session.SIWCNonce)
	if err != nil {
		return err
	}
	if identity == nil || token.RefreshToken == "" {
		return errors.New("SIWC credentials are incomplete")
	}
	account, err = s.accountFor(ctx, id)
	if err != nil {
		return err
	}
	if err = validateSIWCIdentity(account, identity); err != nil {
		return err
	}
	if session.SIWCPreviousGrant != "" {
		plain, _ := s.encryptor.Decrypt(session.SIWCPreviousGrant)
		var previous siwcGrant
		if json.Unmarshal([]byte(plain), &previous) != nil || previous.Subject != identity.Subject {
			return errors.New("SIWC subscriber changed")
		}
	}
	// The issued client pins the authorized workspace upstream. Workspace below
	// is a local account snapshot, not a claim decoded from SIWC auth metadata.
	grant := &siwcGrant{AccessToken: token.AccessToken, RefreshToken: token.RefreshToken, IDToken: token.IDToken, ClientID: clientID, HostID: session.SIWCHostID, Subject: identity.Subject, Email: identity.Email, Workspace: account.GetCredential("chatgpt_account_id"), Scope: token.Scope, ExpiresAt: time.Now().Unix() + token.ExpiresIn}
	raw, err := json.Marshal(grant)
	if err != nil {
		return err
	}
	ciphertext, err := s.encryptor.Encrypt(string(raw))
	if err != nil {
		return errors.New("failed to encrypt SIWC credentials")
	}
	persistCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer stop()
	changed, err := repo.SaveSIWCCredentials(persistCtx, id, session.SIWCExpectedCredentials, session.SIWCPreviousGrant, ciphertext, true, task)
	if err != nil {
		return err
	}
	if !changed {
		return infraerrors.Conflict("OPENAI_SIWC_ACCOUNT_CHANGED", "Account or SIWC registration changed during authorization; retry")
	}
	return nil
}

func (s *OpenAIOAuthReauthService) SIWCAccessToken(ctx context.Context, account *Account, cache OpenAITokenCache) (string, error) {
	_, grant, err := s.readSIWCGrant(ctx, account.ID)
	if err != nil {
		return "", err
	}
	if grant == nil {
		return "", infraerrors.BadRequest("OPENAI_SIWC_AUTH_REQUIRED", "Authorize SIWC for this account first")
	}
	if err = validateSIWCGrant(account, grant); err != nil {
		return "", err
	}
	if grant.ExpiresAt > time.Now().Add(openAITokenRefreshSkew).Unix() {
		return grant.AccessToken, nil
	}
	unlock, err := lockSIWCRefresh(ctx, account.ID, cache)
	if err != nil {
		return "", err
	}
	defer unlock()
	refreshCtx, cancel := context.WithTimeout(ctx, 50*time.Second)
	defer cancel()
	previous, grant, err := s.readSIWCGrant(refreshCtx, account.ID)
	if err != nil || grant == nil {
		return "", errors.New("SIWC authorization is unavailable")
	}
	fresh, err := s.accountFor(refreshCtx, account.ID)
	if err != nil {
		return "", err
	}
	if err = validateSIWCGrant(fresh, grant); err != nil {
		return "", err
	}
	if grant.ExpiresAt > time.Now().Add(openAITokenRefreshSkew).Unix() {
		return grant.AccessToken, nil
	}
	client, ok := s.oauth.oauthClient.(openAISIWCTokenClient)
	if !ok {
		return "", errors.New("SIWC token client is unavailable")
	}
	var proxy string
	_, hasRequestRoute := openAIRequestProxyFromContext(refreshCtx, fresh.ID)
	if fresh.OpenAIRequestProxyEnabled() || hasRequestRoute {
		proxy, err = resolveOpenAIMaintenanceProxy(refreshCtx, fresh, s.oauth.proxyRepo)
	} else {
		proxy, err = s.reauthProxyURL(refreshCtx, fresh.ProxyID)
	}
	if err != nil {
		return "", err
	}
	token, identity, err := client.SIWCToken(refreshCtx, url.Values{"grant_type": {"refresh_token"}, "client_id": {grant.ClientID}, "refresh_token": {grant.RefreshToken}}, proxy, "")
	if err != nil {
		return "", err
	}
	if identity != nil {
		if identity.Subject != grant.Subject {
			return "", errors.New("SIWC refresh subscriber mismatch")
		}
		if err = validateSIWCIdentity(fresh, identity); err != nil {
			return "", err
		}
	}
	grant.AccessToken = token.AccessToken
	grant.ExpiresAt = time.Now().Unix() + token.ExpiresIn
	if token.RefreshToken != "" {
		grant.RefreshToken = token.RefreshToken
	}
	if token.IDToken != "" {
		grant.IDToken = token.IDToken
	}
	if token.Scope != "" {
		grant.Scope = token.Scope
	}
	raw, err := json.Marshal(grant)
	if err != nil {
		return "", err
	}
	replacement, err := s.encryptor.Encrypt(string(raw))
	if err != nil {
		return "", errors.New("failed to encrypt refreshed SIWC credentials")
	}
	repo, err := s.siwcRepository()
	if err != nil {
		return "", err
	}
	persistCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer stop()
	changed, err := repo.SaveSIWCCredentials(persistCtx, account.ID, fresh.Credentials, previous, replacement, false, nil)
	if err != nil || !changed {
		return "", errors.New("SIWC credentials changed or could not be saved; retry later")
	}
	return grant.AccessToken, nil
}

func (s *OpenAIOAuthReauthService) rejectSIWCAccessToken(ctx context.Context, account *Account, token string, cache OpenAITokenCache) {
	if account != nil && account.AuthConnectionID != "" {
		_ = s.FailAuthConnection(ctx, account, 401)
		return
	}
	markCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	unlock, err := lockSIWCRefresh(markCtx, account.ID, cache)
	if err != nil {
		return
	}
	defer unlock()
	previous, grant, err := s.readSIWCGrant(markCtx, account.ID)
	if err != nil || grant == nil || grant.AccessToken != token {
		return
	}
	fresh, err := s.accountFor(markCtx, account.ID)
	if err != nil {
		return
	}
	grant.ExpiresAt = 0
	raw, err := json.Marshal(grant)
	if err != nil {
		return
	}
	ciphertext, err := s.encryptor.Encrypt(string(raw))
	if err != nil {
		return
	}
	repo, err := s.siwcRepository()
	if err != nil {
		return
	}
	_, _ = repo.SaveSIWCCredentials(markCtx, account.ID, fresh.Credentials, previous, ciphertext, false, nil)
}
