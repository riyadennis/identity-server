package integration

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/cucumber/godog"
	"github.com/cucumber/godog/colors"
)

var opts = godog.Options{
	Output: colors.Colored(os.Stdout),
	Format: "progress",
}

// graphqlURL builds the endpoint from GRAPHQL_PORT (set in BeforeScenario),
// matching the route registered in app/gql/graph/server.go.
func graphqlURL() string {
	port := os.Getenv("GRAPHQL_PORT")
	if port == "" {
		port = "8097"
	}
	return fmt.Sprintf("http://localhost:%s/graphql", port)
}

// graphQLRequest is the wire body for a GraphQL operation. OperationName is
// significant here: NeedsAuthMiddleWare (server.go) reads it to decide whether
// the operation is public (Login, Register) or requires a Bearer token.
type graphQLRequest struct {
	Query         string         `json:"query"`
	OperationName string         `json:"operationName,omitempty"`
	Variables     map[string]any `json:"variables,omitempty"`
}

type gqlError struct {
	Message string `json:"message"`
}

type registerResponse struct {
	Data struct {
		Register struct {
			ID    string `json:"id"`
			Email string `json:"email"`
		} `json:"Register"`
	} `json:"data"`
	Errors []gqlError `json:"errors"`
}

type loginResponse struct {
	Data struct {
		Login struct {
			AccessToken string `json:"accessToken"`
			Expiry      string `json:"expiry"`
			TokenType   string `json:"tokenType"`
		} `json:"Login"`
	} `json:"data"`
	Errors []gqlError `json:"errors"`
}

type meResponse struct {
	Data struct {
		Me struct {
			ID            string `json:"id"`
			Email         string `json:"email"`
			Name          string `json:"name"`
			EmailVerified bool   `json:"emailVerified"`
		} `json:"me"`
	} `json:"data"`
	Errors []gqlError `json:"errors"`
}

// post sends a GraphQL request, attaching the Bearer token when provided, and
// returns the raw response body. A non-200 status is surfaced as an error.
func post(req graphQLRequest, token string) ([]byte, error) {
	payload, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequest(http.MethodPost, graphqlURL(), bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if token != "" {
		httpReq.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %s: %s", resp.Status, string(data))
	}

	return data, nil
}

// registerMutation creates a user through the public Register mutation.
func registerMutation(email, password string) (*registerResponse, error) {
	data, err := post(graphQLRequest{
		OperationName: "Register",
		Query: `mutation Register($input: RegisterInput!) {
			Register(input: $input) { id email }
		}`,
		Variables: map[string]any{
			"input": map[string]any{
				"firstName": "Jane",
				"lastName":  "Doe",
				"email":     email,
				"password":  password,
				"terms":     true,
			},
		},
	}, "")
	if err != nil {
		return nil, err
	}

	out := &registerResponse{}
	if err := json.Unmarshal(data, out); err != nil {
		return nil, err
	}
	if len(out.Errors) > 0 {
		return nil, fmt.Errorf("register returned errors: %s", out.Errors[0].Message)
	}

	return out, nil
}

// loginMutation authenticates through the public Login mutation and returns the
// access token used to authorise subsequent protected operations.
func loginMutation(email, password string) (string, error) {
	data, err := post(graphQLRequest{
		OperationName: "Login",
		Query: `mutation Login($input: LoginInput!) {
			Login(input: $input) { accessToken expiry tokenType }
		}`,
		Variables: map[string]any{
			"input": map[string]any{
				"email":    email,
				"password": password,
			},
		},
	}, "")
	if err != nil {
		return "", err
	}

	out := &loginResponse{}
	if err := json.Unmarshal(data, out); err != nil {
		return "", err
	}
	if len(out.Errors) > 0 {
		return "", fmt.Errorf("login returned errors: %s", out.Errors[0].Message)
	}
	if out.Data.Login.AccessToken == "" {
		return "", fmt.Errorf("login returned an empty access token")
	}

	return out.Data.Login.AccessToken, nil
}

// userNode is a single entry in a user listing (the GraphQL User type carries
// no role, so admin/non-admin are told apart by presence in a filtered list).
type userNode struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

type listUsersResponse struct {
	Data struct {
		ListUsers []userNode `json:"listUsers"`
	} `json:"data"`
	Errors []gqlError `json:"errors"`
}

type listUsersByRoleResponse struct {
	Data struct {
		ListUsersByRole []userNode `json:"listUsersByRole"`
	} `json:"data"`
	Errors []gqlError `json:"errors"`
}

// listUsersQuery calls the admin-only listUsers query with the given token. A
// non-admin caller yields a GraphQL error (HTTP 200), surfaced here as an error.
func listUsersQuery(token string) ([]userNode, error) {
	data, err := post(graphQLRequest{
		OperationName: "ListUsers",
		Query:         `query ListUsers { listUsers { id email name } }`,
	}, token)
	if err != nil {
		return nil, err
	}

	out := &listUsersResponse{}
	if err := json.Unmarshal(data, out); err != nil {
		return nil, err
	}
	if len(out.Errors) > 0 {
		return nil, fmt.Errorf("listUsers returned errors: %s", out.Errors[0].Message)
	}

	return out.Data.ListUsers, nil
}

// listUsersByRoleQuery calls the admin-only listUsersByRole query, filtering by
// the given Role enum value ("ADMIN"/"USER").
func listUsersByRoleQuery(token, role string) ([]userNode, error) {
	data, err := post(graphQLRequest{
		OperationName: "ListUsersByRole",
		Query:         `query ListUsersByRole($role: Role!) { listUsersByRole(role: $role) { id email name } }`,
		Variables:     map[string]any{"role": role},
	}, token)
	if err != nil {
		return nil, err
	}

	out := &listUsersByRoleResponse{}
	if err := json.Unmarshal(data, out); err != nil {
		return nil, err
	}
	if len(out.Errors) > 0 {
		return nil, fmt.Errorf("listUsersByRole returned errors: %s", out.Errors[0].Message)
	}

	return out.Data.ListUsersByRole, nil
}

// meQuery reads the profile of the token's subject via the protected me query.
func meQuery(token string) (*meResponse, error) {
	data, err := post(graphQLRequest{
		OperationName: "Me",
		Query: `query Me {
			me { id email name emailVerified }
		}`,
	}, token)
	if err != nil {
		return nil, err
	}

	out := &meResponse{}
	if err := json.Unmarshal(data, out); err != nil {
		return nil, err
	}
	if len(out.Errors) > 0 {
		return nil, fmt.Errorf("me returned errors: %s", out.Errors[0].Message)
	}

	return out, nil
}
