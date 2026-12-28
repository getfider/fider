package apiv1_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/getfider/fider/app"
	"github.com/getfider/fider/app/handlers/apiv1"
	"github.com/getfider/fider/app/models/cmd"
	"github.com/getfider/fider/app/models/entity"
	"github.com/getfider/fider/app/models/query"
	. "github.com/getfider/fider/app/pkg/assert"
	"github.com/getfider/fider/app/pkg/bus"
	"github.com/getfider/fider/app/pkg/mock"
)

// When storage refuses to block the author (the account owner), decline-and-block must
// return 403 and leave the pending item alone.
func TestDeclinePostAndBlock_OwnerCannotBeBlocked(t *testing.T) {
	RegisterT(t)

	bus.AddHandler(func(ctx context.Context, q *query.GetPostByID) error {
		q.Result = &entity.Post{ID: 1, User: mock.JonSnow, IsApproved: false}
		return nil
	})
	bus.AddHandler(func(ctx context.Context, c *cmd.BlockUser) error {
		return app.ErrForbidden
	})
	declined := false
	bus.AddHandler(func(ctx context.Context, c *cmd.DeclinePost) error {
		declined = true
		return nil
	})

	code, _ := mock.NewServer().
		OnTenant(mock.DemoTenant).
		AsUser(mock.AryaStark).
		AddParam("id", 1).
		Execute(apiv1.DeclinePostAndBlock())

	Expect(code).Equals(http.StatusForbidden)
	Expect(declined).IsFalse()
}

func TestDeclineCommentAndBlock_OwnerCannotBeBlocked(t *testing.T) {
	RegisterT(t)

	bus.AddHandler(func(ctx context.Context, q *query.GetCommentByID) error {
		q.Result = &entity.Comment{ID: 1, User: mock.JonSnow, IsApproved: false}
		return nil
	})
	bus.AddHandler(func(ctx context.Context, c *cmd.BlockUser) error {
		return app.ErrForbidden
	})
	declined := false
	bus.AddHandler(func(ctx context.Context, c *cmd.DeclineComment) error {
		declined = true
		return nil
	})

	code, _ := mock.NewServer().
		OnTenant(mock.DemoTenant).
		AsUser(mock.AryaStark).
		AddParam("id", 1).
		Execute(apiv1.DeclineCommentAndBlock())

	Expect(code).Equals(http.StatusForbidden)
	Expect(declined).IsFalse()
}
