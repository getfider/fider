package apiv1_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/getfider/fider/app"

	"github.com/getfider/fider/app/handlers/apiv1"
	"github.com/getfider/fider/app/models/cmd"
	"github.com/getfider/fider/app/models/entity"
	"github.com/getfider/fider/app/models/enum"
	"github.com/getfider/fider/app/models/query"
	. "github.com/getfider/fider/app/pkg/assert"
	"github.com/getfider/fider/app/pkg/bus"
	"github.com/getfider/fider/app/pkg/mock"
)

func TestListUsersHandler(t *testing.T) {
	RegisterT(t)

	bus.AddHandler(func(ctx context.Context, q *query.SearchUsers) error {
		q.Result = []*entity.User{
			{ID: 1, Name: "User 1"},
			{ID: 2, Name: "User 2"},
		}
		q.TotalCount = 2
		return nil
	})

	server := mock.NewServer()

	status, query := server.
		AsUser(mock.JonSnow).
		ExecuteAsJSON(apiv1.ListUsers())

	Expect(status).Equals(http.StatusOK)
	Expect(query.IsArray()).IsFalse() // Should be an object, not an array
	Expect(query.Int32("totalCount")).Equals(2)
	Expect(query.Contains("users")).IsTrue()
}

func TestListUsersHandler_ClampsLimit(t *testing.T) {
	RegisterT(t)

	var searchUsers *query.SearchUsers
	bus.AddHandler(func(ctx context.Context, q *query.SearchUsers) error {
		searchUsers = q
		return nil
	})

	status, response := mock.NewServer().
		AsUser(mock.JonSnow).
		WithURL("http://demo.test.fider.io/api/v1/users?limit=2000000000").
		ExecuteAsJSON(apiv1.ListUsers())

	Expect(status).Equals(http.StatusOK)
	Expect(searchUsers.Limit).Equals(100)
	Expect(response.Int32("limit")).Equals(100)
}

func TestCreateUser_ExistingEmail(t *testing.T) {
	RegisterT(t)

	server := mock.NewServer()

	bus.AddHandler(func(ctx context.Context, q *query.GetUserByProvider) error {
		return app.ErrNotFound
	})

	bus.AddHandler(func(ctx context.Context, q *query.GetUserByEmail) error {
		if q.Email == mock.AryaStark.Email {
			q.Result = mock.AryaStark
			return nil
		}
		return app.ErrNotFound
	})

	var newProvider *cmd.RegisterUserProvider
	bus.AddHandler(func(ctx context.Context, c *cmd.RegisterUserProvider) error {
		newProvider = c
		return nil
	})

	status, query := server.
		AsUser(mock.JonSnow).
		OnTenant(mock.DemoTenant).
		ExecutePostAsJSON(apiv1.CreateUser(),
			`{
				"name": "Arya",
				"email": "arya.stark@got.com",
				"reference": "AA564645"
			}`)

	Expect(status).Equals(http.StatusOK)
	id := query.Int32("id")
	Expect(id).Equals(mock.AryaStark.ID)
	Expect(newProvider.UserID).Equals(id)
	Expect(newProvider.ProviderName).Equals("reference")
	Expect(newProvider.ProviderUID).Equals("AA564645")
}

func TestCreateUser_ExistingEmail_NoReference(t *testing.T) {
	RegisterT(t)

	server := mock.NewServer()

	bus.AddHandler(func(ctx context.Context, q *query.GetUserByProvider) error {
		return app.ErrNotFound
	})

	bus.AddHandler(func(ctx context.Context, q *query.GetUserByEmail) error {
		if q.Email == mock.AryaStark.Email {
			q.Result = mock.AryaStark
			return nil
		}
		return app.ErrNotFound
	})

	status, query := server.
		AsUser(mock.JonSnow).
		OnTenant(mock.DemoTenant).
		ExecutePostAsJSON(apiv1.CreateUser(),
			`{
				"name": "Arya",
				"email": "arya.stark@got.com"
			}`)

	Expect(status).Equals(http.StatusOK)
	Expect(query.Int32("id")).Equals(mock.AryaStark.ID)
}

func TestCreateUser_NewUser(t *testing.T) {
	RegisterT(t)

	server := mock.NewServer()

	var newUser *entity.User

	bus.AddHandler(func(ctx context.Context, q *query.GetUserByProvider) error {
		if newUser != nil {
			if q.Provider == newUser.Providers[0].Name && q.UID == newUser.Providers[0].UID {
				q.Result = newUser
				return nil
			}
		}
		return app.ErrNotFound
	})

	bus.AddHandler(func(ctx context.Context, q *query.GetUserByEmail) error {
		return app.ErrNotFound
	})

	bus.AddHandler(func(ctx context.Context, c *cmd.RegisterUser) error {
		if newUser != nil {
			panic("newUser is already set")
		}

		c.User.ID = 1
		newUser = c.User
		return nil
	})

	bus.AddHandler(func(ctx context.Context, c *cmd.RegisterUserProvider) error {
		if c.UserID == newUser.ID {
			newUser.Providers = append(newUser.Providers, &entity.UserProvider{
				Name: c.ProviderName,
				UID:  c.ProviderUID,
			})
		}
		return nil
	})

	status, query := server.
		AsUser(mock.JonSnow).
		OnTenant(mock.DemoTenant).
		ExecutePostAsJSON(apiv1.CreateUser(),
			`{
				"name": "Martin",
				"email": "martin@company.com",
				"reference": "89014714"
			}`)

	Expect(status).Equals(http.StatusOK)
	userID := query.Int32("id")
	Expect(newUser.ID).Equals(userID)
	Expect(newUser.Name).Equals("Martin")
	Expect(newUser.Email).Equals("martin@company.com")
	Expect(newUser.Tenant).Equals(mock.DemoTenant)
	Expect(newUser.Role).Equals(enum.RoleVisitor)
	Expect(newUser.Providers).HasLen(1)
	Expect(newUser.Providers[0].UID).Equals("89014714")
	Expect(newUser.Providers[0].Name).Equals("reference")

	// Try to recreate another user with same reference
	status, query = server.
		AsUser(mock.JonSnow).
		OnTenant(mock.DemoTenant).
		ExecutePostAsJSON(apiv1.CreateUser(),
			`{
				"name": "The Other Martin",
				"reference": "89014714"
			}`)

	Expect(status).Equals(http.StatusOK)
	theOtherUserID := query.Int32("id")
	Expect(theOtherUserID).Equals(userID)
}

func TestDeleteUserHandler(t *testing.T) {
	RegisterT(t)

	bus.AddHandler(func(ctx context.Context, q *query.GetUserByID) error {
		q.Result = mock.AryaStark
		return nil
	})

	var deleteCmd *cmd.DeleteUser
	bus.AddHandler(func(ctx context.Context, c *cmd.DeleteUser) error {
		deleteCmd = c
		return nil
	})

	code, _ := mock.NewServer().
		OnTenant(mock.DemoTenant).
		AsUser(mock.JonSnow).
		AddParam("userID", mock.AryaStark.ID).
		Execute(apiv1.DeleteUser())

	Expect(code).Equals(http.StatusOK)
	Expect(deleteCmd.UserID).Equals(mock.AryaStark.ID)
}

func TestDeleteUserHandler_NotFound(t *testing.T) {
	RegisterT(t)

	bus.AddHandler(func(ctx context.Context, q *query.GetUserByID) error {
		return app.ErrNotFound
	})

	var deleteCmd *cmd.DeleteUser
	bus.AddHandler(func(ctx context.Context, c *cmd.DeleteUser) error {
		deleteCmd = c
		return nil
	})

	code, _ := mock.NewServer().
		OnTenant(mock.DemoTenant).
		AsUser(mock.JonSnow).
		AddParam("userID", 999).
		Execute(apiv1.DeleteUser())

	Expect(code).Equals(http.StatusNotFound)
	Expect(deleteCmd).IsNil()
}

func TestDeleteUserHandler_Forbidden(t *testing.T) {
	RegisterT(t)

	var deleteCmd *cmd.DeleteUser
	bus.AddHandler(func(ctx context.Context, c *cmd.DeleteUser) error {
		deleteCmd = c
		return nil
	})

	testCases := []struct {
		user   *entity.User
		target int
	}{
		{mock.AryaStark, mock.JonSnow.ID}, // non-admin
		{mock.JonSnow, mock.JonSnow.ID},   // self
	}

	for _, tc := range testCases {
		code, _ := mock.NewServer().
			OnTenant(mock.DemoTenant).
			AsUser(tc.user).
			AddParam("userID", tc.target).
			Execute(apiv1.DeleteUser())

		Expect(code).Equals(http.StatusForbidden)
	}
	Expect(deleteCmd).IsNil()
}

func TestDeleteUserHandler_Administrator(t *testing.T) {
	RegisterT(t)

	otherAdmin := &entity.User{ID: 42, Tenant: mock.DemoTenant, Role: enum.RoleAdministrator}
	bus.AddHandler(func(ctx context.Context, q *query.GetUserByID) error {
		q.Result = otherAdmin
		return nil
	})

	var deleteCmd *cmd.DeleteUser
	bus.AddHandler(func(ctx context.Context, c *cmd.DeleteUser) error {
		deleteCmd = c
		return nil
	})

	code, _ := mock.NewServer().
		OnTenant(mock.DemoTenant).
		AsUser(mock.JonSnow).
		AddParam("userID", otherAdmin.ID).
		Execute(apiv1.DeleteUser())

	Expect(code).Equals(http.StatusBadRequest)
	Expect(deleteCmd).IsNil()
}
