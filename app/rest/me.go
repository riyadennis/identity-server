package rest

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/riyadennis/identity-server/internal/business/store"
	"github.com/riyadennis/identity-server/internal/foundation"
	"github.com/riyadennis/identity-server/internal/foundation/middleware"
)

var (
	errInvalidClaims = errors.New("invalid token claims")
	errUserNotFound  = errors.New("user not found")
	errFetchUser     = errors.New("failed to fetch user")
)

// MeResponse is the profile of the authenticated user.
type MeResponse struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Role      string `json:"role"`
}

// Me @Summary      Current user profile
//
//	@Description	Returns the profile of the user identified by the bearer token's subject
//	@Tags			User
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Success		200	{object}	MeResponse
//	@Failure		401	{object}	foundation.Response
//	@Failure		404	{object}	foundation.Response
//	@Failure		500	{object}	foundation.Response
//	@Router			/user/me [get]
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	claims, ok := middleware.ClaimsFromContext(r.Context())
	if !ok || claims.Subject == "" {
		foundation.ErrorResponse(w, http.StatusUnauthorized, errInvalidClaims, foundation.UnAuthorised)
		return
	}

	u, err := h.Store.Retrieve(r.Context(), claims.Subject)
	if err != nil {
		h.Logger.Errorf("failed to retrieve user %s: %v", claims.Subject, err)
		foundation.ErrorResponse(w, http.StatusInternalServerError, errFetchUser, foundation.DatabaseError)
		return
	}
	if u == nil {
		foundation.ErrorResponse(w, http.StatusNotFound, errUserNotFound, foundation.UserDoNotExist)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	err = json.NewEncoder(w).Encode(MeResponse{
		ID:        claims.Subject,
		Email:     u.Email,
		FirstName: u.FirstName,
		LastName:  u.LastName,
		Role:      store.NormaliseRole(u.Role),
	})
	if err != nil {
		h.Logger.Errorf("json encoding failed: %v", err)
	}
}
