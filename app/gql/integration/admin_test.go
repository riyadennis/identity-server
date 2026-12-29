package integration

import (
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cucumber/godog"
)

func TestAdmin(t *testing.T) {
	runSuite(t, "admin tests", "features/admin.feature", (&AdminTest{}).InitializeScenario)
}

// memberSeq keeps registered member emails unique within a run: the Background
// registers a fresh member per scenario, so a fixed email would collide.
var memberSeq atomic.Int64

func uniqueMemberEmail() string {
	return fmt.Sprintf("member-%d-%d@acme.test", time.Now().UnixNano(), memberSeq.Add(1))
}

// AdminTest carries the admin token, the per-scenario member, and the result of
// the most recent listing across the steps of a scenario.
type AdminTest struct {
	adminToken  string
	memberEmail string
	memberToken string
	results     []userNode
	listErr     error
}

func (a *AdminTest) InitializeScenario(ctx *godog.ScenarioContext) {
	ctx.Before(ensureServer)
	ctx.Step(`^an admin is logged in$`, a.anAdminIsLoggedIn)
	ctx.Step(`^a member user has registered and logged in$`, a.aMemberHasRegisteredAndLoggedIn)
	ctx.Step(`^the admin lists all users$`, a.theAdminListsAllUsers)
	ctx.Step(`^the admin lists users with role "([^"]*)"$`, a.theAdminListsUsersWithRole)
	ctx.Step(`^the member user tries to list all users$`, a.theMemberTriesToListAllUsers)
	ctx.Step(`^the results include the member user$`, a.theResultsIncludeTheMember)
	ctx.Step(`^the results include the admin$`, a.theResultsIncludeTheAdmin)
	ctx.Step(`^the results do not include the member user$`, a.theResultsDoNotIncludeTheMember)
	ctx.Step(`^the results do not include the admin$`, a.theResultsDoNotIncludeTheAdmin)
	ctx.Step(`^the request is forbidden$`, a.theRequestIsForbidden)
}

func (a *AdminTest) anAdminIsLoggedIn() error {
	token, err := loginMutation(adminEmail, adminPassword)
	if err != nil {
		return fmt.Errorf("admin login failed: %w", err)
	}
	a.adminToken = token
	return nil
}

func (a *AdminTest) aMemberHasRegisteredAndLoggedIn() error {
	email := uniqueMemberEmail()
	password := randomSecret()
	if _, err := registerMutation(email, password); err != nil {
		return err
	}
	token, err := loginMutation(email, password)
	if err != nil {
		return err
	}
	a.memberEmail = email
	a.memberToken = token
	return nil
}

func (a *AdminTest) theAdminListsAllUsers() error {
	results, err := listUsersQuery(a.adminToken)
	if err != nil {
		return err
	}
	a.results = results
	return nil
}

func (a *AdminTest) theAdminListsUsersWithRole(role string) error {
	results, err := listUsersByRoleQuery(a.adminToken, role)
	if err != nil {
		return err
	}
	a.results = results
	return nil
}

// theMemberTriesToListAllUsers records the error rather than failing the step:
// a non-admin caller is expected to be rejected, and the assertion is made by
// the "request is forbidden" step.
func (a *AdminTest) theMemberTriesToListAllUsers() error {
	_, a.listErr = listUsersQuery(a.memberToken)
	return nil
}

func (a *AdminTest) theResultsIncludeTheMember() error {
	if !containsEmail(a.results, a.memberEmail) {
		return fmt.Errorf("expected results to include member %q, got %v", a.memberEmail, emails(a.results))
	}
	return nil
}

func (a *AdminTest) theResultsIncludeTheAdmin() error {
	if !containsEmail(a.results, adminEmail) {
		return fmt.Errorf("expected results to include admin %q, got %v", adminEmail, emails(a.results))
	}
	return nil
}

func (a *AdminTest) theResultsDoNotIncludeTheMember() error {
	if containsEmail(a.results, a.memberEmail) {
		return fmt.Errorf("expected results to exclude member %q, got %v", a.memberEmail, emails(a.results))
	}
	return nil
}

func (a *AdminTest) theResultsDoNotIncludeTheAdmin() error {
	if containsEmail(a.results, adminEmail) {
		return fmt.Errorf("expected results to exclude admin %q, got %v", adminEmail, emails(a.results))
	}
	return nil
}

func (a *AdminTest) theRequestIsForbidden() error {
	if a.listErr == nil {
		return fmt.Errorf("expected a forbidden error, got none")
	}
	if !strings.Contains(a.listErr.Error(), "forbidden") {
		return fmt.Errorf("expected a forbidden error, got: %v", a.listErr)
	}
	return nil
}

func containsEmail(users []userNode, email string) bool {
	for _, u := range users {
		if strings.EqualFold(u.Email, email) {
			return true
		}
	}
	return false
}

func emails(users []userNode) []string {
	out := make([]string, 0, len(users))
	for _, u := range users {
		out = append(out, u.Email)
	}
	return out
}
