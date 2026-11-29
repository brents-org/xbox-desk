package auth

import (
	"context"

	"github.com/AzureAD/microsoft-authentication-library-for-go/apps/public"
	"github.com/brents-org/xbox-desk/internal/config"
	"github.com/brents-org/xbox-desk/internal/xbox"
)

var scopes = []string{"XboxLive.signin", "XboxLive.offline_access"}

type SignIn struct {
	client      public.Client
	redirectURI string
}

func New(cfg config.Xbox, tokenCache *FileCache) (*SignIn, error) {
	client, err := public.New(cfg.ClientID, public.WithAuthority(cfg.Authority), public.WithCache(tokenCache))
	if err != nil {
		return nil, err
	}
	return &SignIn{client: client, redirectURI: cfg.RedirectURI}, nil
}

func (s *SignIn) AccessToken(ctx context.Context, interactive bool) (string, error) {
	accounts, err := s.client.Accounts(ctx)
	if err != nil {
		return "", err
	}
	if len(accounts) > 0 {
		result, err := s.client.AcquireTokenSilent(ctx, scopes, public.WithSilentAccount(accounts[0]))
		if err == nil {
			return result.AccessToken, nil
		}
	}
	if !interactive {
		return "", xbox.ErrNotSignedIn
	}
	result, err := s.client.AcquireTokenInteractive(ctx, scopes, public.WithRedirectURI(s.redirectURI))
	if err != nil {
		return "", err
	}
	return result.AccessToken, nil
}

func (s *SignIn) SignedIn(ctx context.Context) bool {
	accounts, err := s.client.Accounts(ctx)
	return err == nil && len(accounts) > 0
}

func (s *SignIn) SignOut(ctx context.Context) error {
	accounts, err := s.client.Accounts(ctx)
	if err != nil {
		return err
	}
	for _, account := range accounts {
		if err := s.client.RemoveAccount(ctx, account); err != nil {
			return err
		}
	}
	return nil
}
