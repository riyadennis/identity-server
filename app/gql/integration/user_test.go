package integration

import (
	"fmt"
	"testing"

	"github.com/cucumber/godog"
)

func TestUsers(t *testing.T) {
	runSuite(t, "user tests", "features/user.feature", (&UserTest{}).InitializeScenario)
}

// UserTest carries state across the steps of a scenario. The password is
// generated at registration time rather than taken from the feature file, so no
// credential-shaped literal lives in the repo.
type UserTest struct {
	email    string
	password string
	token    string
}

func (u *UserTest) InitializeScenario(ctx *godog.ScenarioContext) {
	ctx.Before(ensureServer)
	ctx.Step(`^I register with email "([^"]*)"$`, u.iRegisterWith)
	ctx.Step(`^I log in with that email$`, u.iLogIn)
	ctx.Step(`^I can read my profile and the email is "([^"]*)"$`, u.iCanReadMyProfile)
}

func (u *UserTest) iRegisterWith(email string) error {
	u.password = randomSecret()
	resp, err := registerMutation(email, u.password)
	if err != nil {
		return err
	}
	if resp.Data.Register.Email != email {
		return fmt.Errorf("expected registered email %q, got %q", email, resp.Data.Register.Email)
	}
	u.email = email
	return nil
}

func (u *UserTest) iLogIn() error {
	token, err := loginMutation(u.email, u.password)
	if err != nil {
		return err
	}
	u.token = token
	return nil
}

func (u *UserTest) iCanReadMyProfile(expectedEmail string) error {
	if u.token == "" {
		return fmt.Errorf("no access token available; log in step must run first")
	}
	resp, err := meQuery(u.token)
	if err != nil {
		return err
	}
	if resp.Data.Me.Email != expectedEmail {
		return fmt.Errorf("expected profile email %q, got %q", expectedEmail, resp.Data.Me.Email)
	}
	return nil
}
