package authn

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/imeghazi/jellypick/backend/internal/config"
)

// OIDCClient authenticates against the configured OpenID Connect provider using
// the authorization code flow. It is only constructed when the provider is
// enabled, so a deployment without one pays nothing for it.
type OIDCClient struct {
	cfg         config.OIDCConfig
	provider    *oidc.Provider
	verifier    *oidc.IDTokenVerifier
	oauth       *oauth2.Config
	redirectURI string
}

// profileClaims are the provider assertions the members table needs. Authelia
// reports the display name under "name" and a login handle under
// "preferred_username"; other providers may report neither.
type profileClaims struct {
	Name              string `json:"name"`
	PreferredUsername string `json:"preferred_username"`
	Email             string `json:"email"`
	EmailVerified     bool   `json:"email_verified"`
}

// NewOIDCClient discovers the provider metadata and prepares the client. It
// returns an error when the provider is enabled but unreachable, so a
// misconfiguration is reported at startup rather than at first sign-in.
func NewOIDCClient(ctx context.Context, cfg *config.Config) (*OIDCClient, error) {
	if !cfg.OIDC.Enabled {
		return nil, nil
	}

	provider, err := oidc.NewProvider(ctx, cfg.OIDC.IssuerURL)
	if err != nil {
		return nil, fmt.Errorf("discovering the OIDC provider at %q: %w", cfg.OIDC.IssuerURL, err)
	}

	client := &OIDCClient{
		cfg:         cfg.OIDC,
		provider:    provider,
		verifier:    provider.Verifier(&oidc.Config{ClientID: cfg.OIDC.ClientID}),
		redirectURI: cfg.Server.PublicBaseURL + oidcCallbackPath,
	}
	client.oauth = &oauth2.Config{
		ClientID:     cfg.OIDC.ClientID,
		ClientSecret: cfg.OIDC.ClientSecret,
		RedirectURL:  client.redirectURI,
		Endpoint:     provider.Endpoint(),
		Scopes:       cfg.OIDC.Scopes,
	}
	return client, nil
}

// oidcCallbackPath is the route the provider redirects back to, relative to the
// public base URL.
const oidcCallbackPath = "/api/v1/auth/oidc/callback"

// Enabled reports whether the provider is configured.
func (c *OIDCClient) Enabled() bool {
	return c != nil
}

// ProviderName is the label shown on the login button.
func (c *OIDCClient) ProviderName() string {
	if c == nil {
		return ""
	}
	return c.cfg.ProviderName
}

// AuthCodeURL builds the URL the browser is redirected to, carrying the state
// that binds the callback to this attempt, the nonce the ID token must echo, and
// the PKCE challenge derived from the verifier kept in the state cookie.
func (c *OIDCClient) AuthCodeURL(state, verifier string) string {
	return c.oauth.AuthCodeURL(state, oidc.Nonce(state), oauth2.S256ChallengeOption(verifier))
}

// Exchange swaps an authorization code for a provider identity.
//
// The ID token signature is verified against the provider metadata and its
// audience is checked against the configured client identifier, so a token issued
// to another client cannot be replayed here. The PKCE verifier must match the
// challenge sent with the authorization request, and the token must carry the
// nonce bound to this attempt, so a token minted for another login is refused.
func (c *OIDCClient) Exchange(ctx context.Context, code, nonce, verifier string) (Identity, error) {
	token, err := c.oauth.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return Identity{}, fmt.Errorf("exchanging the authorization code: %w", err)
	}

	raw, ok := token.Extra("id_token").(string)
	if !ok || raw == "" {
		return Identity{}, errors.New("the provider did not return an ID token")
	}

	idToken, err := c.verifier.Verify(ctx, raw)
	if err != nil {
		return Identity{}, fmt.Errorf("verifying the ID token: %w", err)
	}

	if subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(nonce)) != 1 || nonce == "" {
		return Identity{}, errors.New("the ID token nonce does not match this sign-in attempt")
	}

	var claims profileClaims
	if err := idToken.Claims(&claims); err != nil {
		return Identity{}, fmt.Errorf("reading the ID token claims: %w", err)
	}

	if idToken.Subject == "" {
		return Identity{}, errors.New("the ID token carries no subject")
	}

	email := strings.TrimSpace(claims.Email)
	displayName := firstNonEmpty(claims.Name, claims.PreferredUsername)
	if displayName == "" {
		displayName = localPartOf(email)
	}
	if displayName == "" {
		displayName = idToken.Subject
	}

	return Identity{
		Subject:       idToken.Subject,
		Email:         email,
		EmailVerified: claims.EmailVerified,
		DisplayName:   displayName,
		Local:         false,
	}, nil
}

// firstNonEmpty returns the first argument that is not blank.
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// localPartOf returns the part of an email address before the @ sign.
func localPartOf(email string) string {
	if at := strings.IndexRune(email, '@'); at > 0 {
		return email[:at]
	}
	return ""
}
