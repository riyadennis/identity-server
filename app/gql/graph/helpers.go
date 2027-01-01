package graph

import (
	"context"

	"github.com/riyadennis/identity-server/app/gql/graph/model"
	"github.com/riyadennis/identity-server/internal/business"
	"github.com/riyadennis/identity-server/internal/business/store"
)

func (r *mutationResolver) insertUser(ctx context.Context, input model.RegisterInput, createdBy string) (*model.RegisterResponse, error) {
	u := &store.User{
		FirstName: input.FirstName,
		LastName:  input.LastName,
		Email:     input.Email,
		Password:  input.Password,
		Terms:     input.Terms,
		CreatedBy: createdBy,
	}
	if input.Company != nil {
		u.Company = *input.Company
	}
	if input.PostCode != nil {
		u.PostCode = *input.PostCode
	}

	helper := business.NewHelper(r.Store, r.Authenticator, r.Logger)
	created, err := helper.Register(ctx, u)
	if err != nil {
		return nil, err
	}

	return &model.RegisterResponse{
		ID:        &created.ID,
		FirstName: &created.FirstName,
		LastName:  &created.LastName,
		Email:     &created.Email,
		Company:   &created.Company,
		PostCode:  &created.PostCode,
		Terms:     &created.Terms,
		CreatedAt: &created.CreatedAt,
	}, nil
}
