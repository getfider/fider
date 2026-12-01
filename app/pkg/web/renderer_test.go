package web_test

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/getfider/fider/app"
	"github.com/getfider/fider/app/models/dto"
	"github.com/getfider/fider/app/models/entity"
	"github.com/getfider/fider/app/models/enum"

	"github.com/getfider/fider/app/models/query"
	. "github.com/getfider/fider/app/pkg/assert"
	"github.com/getfider/fider/app/pkg/bus"
	"github.com/getfider/fider/app/pkg/env"
	"github.com/getfider/fider/app/pkg/markdown"
	"github.com/getfider/fider/app/pkg/web"
)

func compareRendererResponse(buf *bytes.Buffer, fileName string, ctx *web.Context) {
	// os.WriteFile(env.Path(fileName), []byte(strings.ReplaceAll(buf.String(), ctx.ContextID(), "CONTEXT_ID")), 0744)
	bytes, err := os.ReadFile(env.Path(fileName))
	Expect(err).IsNil()
	Expect(strings.ReplaceAll(buf.String(), ctx.ContextID(), "CONTEXT_ID")).Equals(string(bytes))
}

func TestRenderer_Basic(t *testing.T) {
	RegisterT(t)

	bus.AddHandler(func(ctx context.Context, q *query.ListActiveOAuthProviders) error {
		return nil
	})

	buf := new(bytes.Buffer)
	ctx := newGetContext("https://demo.test.fider.io:3000/", nil)
	renderer := web.NewRenderer()
	renderer.Render(buf, http.StatusOK, web.Props{}, ctx)
	compareRendererResponse(buf, "/app/pkg/web/testdata/basic.html", ctx)
}

func TestRenderer_WithChunkPreload(t *testing.T) {
	RegisterT(t)

	bus.AddHandler(func(ctx context.Context, q *query.ListActiveOAuthProviders) error {
		return nil
	})

	buf := new(bytes.Buffer)
	ctx := newGetContext("https://demo.test.fider.io:3000/", nil)
	renderer := web.NewRenderer()
	renderer.Render(buf, http.StatusOK, web.Props{Page: "Test.page"}, ctx)
	compareRendererResponse(buf, "/app/pkg/web/testdata/chunk.html", ctx)
}

func TestRenderer_Tenant(t *testing.T) {
	RegisterT(t)

	bus.AddHandler(func(ctx context.Context, q *query.ListActiveOAuthProviders) error {
		return nil
	})

	buf := new(bytes.Buffer)
	ctx := newGetContext("https://demo.test.fider.io:3000/", nil)
	ctx.SetTenant(&entity.Tenant{Name: "Game of Thrones"})
	renderer := web.NewRenderer()
	renderer.Render(buf, http.StatusOK, web.Props{}, ctx)
	compareRendererResponse(buf, "/app/pkg/web/testdata/tenant.html", ctx)
}

func TestRenderer_WithCanonicalURL(t *testing.T) {
	RegisterT(t)

	bus.AddHandler(func(ctx context.Context, q *query.ListActiveOAuthProviders) error {
		return nil
	})

	buf := new(bytes.Buffer)
	ctx := newGetContext("https://demo.test.fider.io:3000/", nil)
	ctx.SetCanonicalURL("http://feedback.demo.org")
	renderer := web.NewRenderer()
	renderer.Render(buf, http.StatusOK, web.Props{}, ctx)
	compareRendererResponse(buf, "/app/pkg/web/testdata/canonical.html", ctx)
}

func TestRenderer_Home(t *testing.T) {
	RegisterT(t)

	bus.AddHandler(func(ctx context.Context, q *query.ListActiveOAuthProviders) error {
		return nil
	})

	buf := new(bytes.Buffer)
	ctx := newGetContext("https://demo.test.fider.io:3000/", nil)
	renderer := web.NewRenderer()
	renderer.Render(buf, http.StatusOK, web.Props{
		Title:       "My Page Title",
		Description: "My Page Description",
		Data: web.Map{
			"posts":          make([]web.Map, 0),
			"tags":           make([]web.Map, 0),
			"countPerStatus": web.Map{},
		},
	}, ctx)

	compareRendererResponse(buf, "/app/pkg/web/testdata/home.html", ctx)
}

func TestRenderer_DescriptionIsEscapedOnce(t *testing.T) {
	RegisterT(t)

	bus.AddHandler(func(ctx context.Context, q *query.ListActiveOAuthProviders) error {
		return nil
	})

	buf := new(bytes.Buffer)
	ctx := newGetContext("https://demo.test.fider.io:3000/", nil)
	renderer := web.NewRenderer()
	renderer.Render(buf, http.StatusOK, web.Props{
		Title:       "My Page Title",
		Description: markdown.PlainText("**Tom & Jerry** `<details>`") + ` "><script>alert(1)</script>`,
	}, ctx)

	expected := `content="Tom &amp; Jerry &lt;details&gt; &#34;&gt;&lt;script&gt;alert(1)&lt;/script&gt;"`
	Expect(buf.String()).ContainsSubstring(`<meta name="description" ` + expected + ` />`)
	Expect(buf.String()).ContainsSubstring(`<meta property="og:description" ` + expected + ` />`)
}

func TestRenderer_Home_SSR(t *testing.T) {
	RegisterT(t)

	bus.AddHandler(func(ctx context.Context, q *query.ListActiveOAuthProviders) error {
		return nil
	})

	buf := new(bytes.Buffer)
	ctx := newGetContext("https://demo.test.fider.io:3000/", map[string]string{
		"User-Agent": "Googlebot",
	})
	ctx.SetTenant(&entity.Tenant{
		Locale: "en",
	})
	renderer := web.NewRenderer()
	renderer.Render(buf, http.StatusOK, web.Props{
		Page:        "Test.page",
		Title:       "My Page Title",
		Description: "My Page Description",
		Data: web.Map{
			"posts":          make([]web.Map, 0),
			"tags":           make([]web.Map, 0),
			"countPerStatus": web.Map{},
		},
	}, ctx)

	compareRendererResponse(buf, "/app/pkg/web/testdata/home_ssr.html", ctx)
}

func TestRenderer_AuthenticatedUser(t *testing.T) {
	RegisterT(t)

	bus.AddHandler(func(ctx context.Context, q *query.ListActiveOAuthProviders) error {
		return nil
	})

	buf := new(bytes.Buffer)
	ctx := newGetContext("https://demo.test.fider.io:3000/", nil)
	ctx.SetUser(&entity.User{
		ID:         5,
		Name:       "Jon Snow",
		Email:      "jon.snow@got.com",
		Status:     enum.UserActive,
		Role:       enum.RoleAdministrator,
		AvatarType: enum.AvatarTypeGravatar,
		AvatarURL:  "https://demo.test.fider.io:3000/static/avatars/gravatar/5/Jon%20Snow",
	})
	renderer := web.NewRenderer()
	renderer.Render(buf, http.StatusOK, web.Props{
		Title:       "My Page Title",
		Description: "My Page Description",
	}, ctx)

	compareRendererResponse(buf, "/app/pkg/web/testdata/user.html", ctx)
}

func TestRenderer_WithOAuth(t *testing.T) {
	RegisterT(t)

	bus.AddHandler(func(ctx context.Context, q *query.ListActiveOAuthProviders) error {
		q.Result = []*dto.OAuthProviderOption{
			{
				Provider:         app.GoogleProvider,
				DisplayName:      "Google",
				ClientID:         "1234",
				URL:              "https://demo.test.fider.io:3000/oauth/google",
				CallbackURL:      "https://demo.test.fider.io:3000/oauth/google/callback",
				LogoBlobKey:      "google.png",
				IsCustomProvider: false,
				IsEnabled:        true,
			},
		}
		return nil
	})

	buf := new(bytes.Buffer)
	ctx := newGetContext("https://demo.test.fider.io:3000/", nil)
	renderer := web.NewRenderer()
	renderer.Render(buf, http.StatusOK, web.Props{}, ctx)
	compareRendererResponse(buf, "/app/pkg/web/testdata/oauth.html", ctx)
}

func TestRenderer_FreePlanLimitBanner(t *testing.T) {
	RegisterT(t)

	originalKey, originalMode := env.Config.Stripe.SecretKey, env.Config.HostMode
	defer func() { env.Config.Stripe.SecretKey, env.Config.HostMode = originalKey, originalMode }()

	postCount := 0
	bus.AddHandler(func(ctx context.Context, q *query.ListActiveOAuthProviders) error {
		return nil
	})
	bus.AddHandler(func(ctx context.Context, q *query.CountPostPerStatus) error {
		q.Result = map[enum.PostStatus]int{enum.PostOpen: postCount, enum.PostDeleted: 10}
		return nil
	})

	testCases := []struct {
		name    string
		billing bool
		isPro   bool
		role    enum.Role
		posts   int
		show    bool
	}{
		{"admin over limit", true, false, enum.RoleAdministrator, 250, true},
		{"admin under limit, deleted posts ignored", true, false, enum.RoleAdministrator, 249, false},
		{"pro tenant", true, true, enum.RoleAdministrator, 300, false},
		{"billing disabled", false, false, enum.RoleAdministrator, 300, false},
		{"collaborator", true, false, enum.RoleCollaborator, 300, false},
		{"visitor", true, false, enum.RoleVisitor, 300, false},
	}

	for _, tc := range testCases {
		env.Config.HostMode = "multi"
		env.Config.Stripe.SecretKey = ""
		if tc.billing {
			env.Config.Stripe.SecretKey = "sk_test"
		}
		postCount = tc.posts

		ctx := newGetContext("https://demo.test.fider.io:3000/", nil)
		ctx.SetTenant(&entity.Tenant{ID: 1, IsPro: tc.isPro})
		ctx.SetUser(&entity.User{ID: 1, Role: tc.role})

		user := *web.NewRenderer().PageData(http.StatusOK, web.Props{}, ctx)["user"].(*web.Map)
		_, shown := user["isOverFreePlanLimit"]
		Expect(shown).Equals(tc.show)
	}
}
