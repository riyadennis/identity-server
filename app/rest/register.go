package rest

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/riyadennis/identity-server/internal/business"
	"github.com/riyadennis/identity-server/internal/business/store"
	"github.com/riyadennis/identity-server/internal/foundation"
	"github.com/sirupsen/logrus"
)

// its helps to reuse open db connection.
type Handler struct {
	Store         store.Store
	Authenticator store.Authenticator
	Logger        *logrus.Logger
	TokenConfig   *store.TokenConfig
}

func NewHandler(store store.Store, authenticator store.Authenticator,
	tc *store.TokenConfig, logger *logrus.Logger,
) *Handler {
	return &Handler{
		Store:         store,
		Authenticator: authenticator,
		Logger:        logger,
		TokenConfig:   tc,
	}
}

// Register @Summary     Endpoint to  Register a new user
//
//	@Description	Create a user with email and password
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Param			user	body		store.User	true	"User registration data"
//	@Success		201		{object}	store.User
//	@Failure		400		{object}	foundation.Response
//	@Failure		500		{object}	foundation.Response
//	@Router			/register [post]
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	u := &store.User{}
	if err := json.NewDecoder(r.Body).Decode(u); err != nil {
		h.Logger.Errorf("invalid data in request: %v", err)

		foundation.ErrorResponse(w, http.StatusBadRequest, err, foundation.InvalidRequest)
		return
	}

	// Self-registration never records a creator; the registration rule forces
	// the role, active and id invariants.
	u.CreatedBy = ""

	helper := business.NewHelper(h.Store, h.Authenticator, h.Logger)
	resource, err := helper.Register(r.Context(), u)
	if err != nil {
		h.Logger.Errorf("registration failed: %v", err)

		switch {
		case errors.Is(err, business.ErrEmailExists):
			foundation.ErrorResponse(w, http.StatusBadRequest, err, foundation.EmailAlreadyExists)
		case errors.Is(err, business.ErrReadBack):
			foundation.ErrorResponse(w, http.StatusInternalServerError, err, foundation.DatabaseError)
		default:
			foundation.ErrorResponse(w, http.StatusBadRequest, err, foundation.ValidationFailed)
		}
		return
	}

	resource.Password = "********"
	_ = foundation.Resource(w, http.StatusCreated, resource)
}
