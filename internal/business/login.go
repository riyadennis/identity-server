package business

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/riyadennis/identity-server/internal/business/validation"
	"github.com/riyadennis/identity-server/internal/foundation"
	"github.com/sirupsen/logrus"

	"github.com/riyadennis/identity-server/internal/business/store"
)

type Helper struct {
	Store         store.Store
	Authenticator store.Authenticator
	Logger        *logrus.Logger
}

var (
	errEmailNotFound      = errors.New("email not found")
	errInvalidPassword    = errors.New("invalid password")
	errUserNotFound       = errors.New("user not found")
	errMissingTokenConfig = errors.New("missing token configuration")
)

func NewHelper(s store.Store, a store.Authenticator, l *logrus.Logger) *Helper {
	return &Helper{
		Store:         s,
		Authenticator: a,
		Logger:        l,
	}
}

func (h *Helper) Login(ctx context.Context, tc *store.TokenConfig, email, password string) (*store.Token, error) {
	err := validation.ValidateEmail(email)
	if err != nil {
		return nil, err
	}
	user, err := h.UserCredentialsInDB(ctx, email, password)
	if err != nil {
		// already logged
		return nil, err
	}
	token, err := h.ManageToken(ctx, tc, user.ID)
	if err != nil {
		// already logged
		return nil, err
	}

	return token, nil
}

func (h *Helper) UserCredentialsInDB(ctx context.Context, email, password string) (*store.User, error) {
	user, err := h.Store.Read(ctx, email)
	if err != nil {
		h.Logger.Errorf("failed to find user in DB")
		return nil, errEmailNotFound
	}
	if user == nil {
		h.Logger.Printf("user not found in DB")
		return nil, errEmailNotFound
	}
	valid, err := h.Authenticator.Authenticate(email, password)
	if err != nil {
		h.Logger.Errorf("failed to authenticate provided password %v", err)
		return nil, errInvalidPassword
	}
	if !valid {
		h.Logger.Errorf("failed to authenticate user: %v", err)
		return nil, errInvalidPassword
	}
	return user, nil
}

// ManageToken returns an access token for userID. A stored, unexpired token is reused only when it
// still verifies and its email and role claims match the user's current data; otherwise a new token
// is issued and saved.
func (h *Helper) ManageToken(ctx context.Context, config *store.TokenConfig, userID string) (*store.Token, error) {
	if config == nil {
		return nil, errMissingTokenConfig
	}

	user, err := h.Store.Retrieve(ctx, userID)
	if err != nil {
		h.Logger.Errorf("failed to fetch user from DB: %v", err)
		return nil, err
	}
	if user == nil {
		h.Logger.Errorf("user %s not found while issuing token", userID)
		return nil, errUserNotFound
	}
	role := store.NormaliseRole(user.Role)

	tr, err := h.Authenticator.FetchLoginToken(userID)
	if err != nil {
		h.Logger.Errorf("failed to fetch token from DB: %v", err)
		return nil, err
	}

	// token is present and not expired
	if tr != nil && tr.Expiry.After(time.Now()) {
		token, ok := h.reusableToken(tr, config, userID, user.Email, role)
		if ok {
			h.Logger.Printf("token already exists with id: %s", tr.ID)
			return token, nil
		}
		h.Logger.Infof("stored token %s can't be reused, issuing a new one", tr.ID)
	}

	key, err := fetchPrivateKey(config.PrivateKeyPath(), config.PublicKeyPath())
	if err != nil {
		h.Logger.Errorf("failed to fetch keys: %v", err)
		return nil, err
	}

	claims := store.NewClaims(config, userID, user.Email, role, time.Now().UTC())
	token, err := store.GenerateToken(h.Logger, key, claims)
	if err != nil {
		h.Logger.Errorf("failed to generate token: %v", err)
		return nil, err
	}
	err = h.Authenticator.SaveLoginToken(ctx, &store.TokenRecord{
		UserID: userID,
		Token:  token.AccessToken,
		Expiry: claims.ExpiresAt.Time,
		TTL:    token.TokenTTL,
	})
	if err != nil {
		h.Logger.Printf("token saving failed: %v", err)
		return nil, err
	}

	return token, nil
}

// reusableToken checks a stored token: it must verify against the current config
// (signature, issuer, audience, expiry), belong to userID, carry the user's current email and role,
// and not outlive the configured TTL (which can shrink between releases).
func (h *Helper) reusableToken(tr *store.TokenRecord, config *store.TokenConfig,
	userID, email, role string,
) (*store.Token, bool) {
	claims, err := validation.ValidateToken(validation.BearerSchema+tr.Token, config)
	if err != nil {
		h.Logger.Infof("stored token %s failed validation: %v", tr.ID, err)
		return nil, false
	}
	if claims.Subject != userID || claims.Email != email || claims.Role != role {
		h.Logger.Infof("stored token %s has stale claims", tr.ID)
		return nil, false
	}
	if claims.ExpiresAt.After(time.Now().Add(config.TTL() + time.Minute)) {
		h.Logger.Infof("stored token %s outlives the configured TTL", tr.ID)
		return nil, false
	}

	return &store.Token{
		Status:      http.StatusOK,
		AccessToken: tr.Token,
		TokenType:   "Bearer",
		Expiry:      claims.ExpiresAt.String(),
		TokenTTL:    fmt.Sprintf("%d", claims.ExpiresAt.Unix()),
	}, true
}

func fetchPrivateKey(privateKeyPath, publicKeyPath string) ([]byte, error) {
	if _, err := os.Stat(privateKeyPath); os.IsNotExist(err) {
		err := foundation.GenerateKeys(privateKeyPath, publicKeyPath)
		if err != nil {
			return nil, err
		}
	}

	return os.ReadFile(privateKeyPath)
}
