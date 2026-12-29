package handlers_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/getfider/fider/app"
	"github.com/getfider/fider/app/handlers"
	"github.com/getfider/fider/app/middlewares"
	"github.com/getfider/fider/app/models/query"
	"github.com/getfider/fider/app/pkg/bus"
	"github.com/getfider/fider/app/pkg/env"
	"github.com/getfider/fider/app/pkg/jwt"
	"github.com/getfider/fider/app/pkg/mock"
	"github.com/getfider/fider/app/pkg/web"

	. "github.com/getfider/fider/app/pkg/assert"
)

// useSubPath runs the test as a single host install served on http://feedback.test/feedback
func useSubPath(t *testing.T) {
	prevMode, prevBaseURL := env.Config.HostMode, env.Config.BaseURL
	env.Config.HostMode = "single"
	env.Config.BaseURL = "http://feedback.test/feedback"
	t.Cleanup(func() {
		env.Config.HostMode = prevMode
		env.Config.BaseURL = prevBaseURL
	})

	// Single host mode serves its one tenant whatever the domain
	bus.AddHandler(func(ctx context.Context, q *query.GetTenantByDomain) error {
		q.Result = mock.AvengersTenant
		return nil
	})
}

func executeSubPathCallback(redirect string, tenant bool) (int, *httptest.ResponseRecorder) {
	state, _ := jwt.Encode(jwt.OAuthStateClaims{
		Redirect:      redirect,
		SessionIDHash: hashSession("888"),
	})

	server := mock.NewSingleTenantServer().
		WithURL("http://feedback.test/feedback/oauth/facebook/callback?state="+state+"&code=123").
		AddParam("provider", app.FacebookProvider)
	if tenant {
		server = server.OnTenant(mock.AvengersTenant)
	}
	return server.Execute(handlers.OAuthCallback())
}

func TestCallbackHandler_SubPath_SignIn(t *testing.T) {
	RegisterT(t)
	useSubPath(t)
	mockFacebookProfile()

	code, response := executeSubPathCallback("http://feedback.test/feedback/posts/1", true)
	Expect(code).Equals(http.StatusTemporaryRedirect)

	location, _ := url.Parse(response.Header().Get("Location"))
	Expect(location.Host).Equals("feedback.test")
	Expect(location.Path).Equals("/feedback/oauth/facebook/token")
	Expect(location.Query().Get("redirect")).Equals("/feedback/posts/1")
	Expect(location.Query().Has("code")).IsFalse()
}

// The prefix is part of the allowed origin: the rest of the host may be another app.
func TestCallbackHandler_SubPath_OutsidePrefix(t *testing.T) {
	RegisterT(t)
	useSubPath(t)
	mockFacebookProfile()

	for _, redirect := range []string{
		"http://feedback.test/other",
		"http://feedback.test/feedbackevil",
		"http://feedback.test/feedback/../other",
		"http://feedback.test",
		"http://evil.com/feedback/posts/1",
	} {
		code, _ := executeSubPathCallback(redirect, true)
		Expect(code).Equals(http.StatusForbidden)
	}
}

func TestCallbackHandler_SubPath_SignUp(t *testing.T) {
	RegisterT(t)
	useSubPath(t)
	mockFacebookProfile()

	code, response := executeSubPathCallback("http://feedback.test/feedback/signup", false)
	Expect(code).Equals(http.StatusTemporaryRedirect)

	location, _ := url.Parse(response.Header().Get("Location"))
	Expect(location.Path).Equals("/feedback/signup")
	Expect(location.Query().Get("token")).IsNotEmpty()
}

func TestCallbackHandler_SubPath_Echo(t *testing.T) {
	RegisterT(t)
	useSubPath(t)
	bus.AddHandler(func(ctx context.Context, q *query.GetOAuthRawProfile) error {
		q.Result = `{"id":"FB123"}`
		return nil
	})

	code, response := executeSubPathCallback("http://feedback.test/feedback/oauth/facebook/echo", true)
	Expect(code).Equals(http.StatusTemporaryRedirect)

	location, _ := url.Parse(response.Header().Get("Location"))
	Expect(location.Path).Equals("/feedback/oauth/facebook/echo")
	Expect(location.Query().Get("handoff")).IsNotEmpty()
}

func TestSignInByOAuthHandler_SubPath_WithoutTenant_SignUp(t *testing.T) {
	RegisterT(t)
	useSubPath(t)
	initOAuthWithMocks()

	code, response := mock.NewSingleTenantServer().
		AddParam("provider", app.FacebookProvider).
		AddCookie(web.CookieSessionName, "MY_SESSION_ID").
		WithURL("http://feedback.test/feedback/oauth/facebook?redirect=http://feedback.test/feedback/signup").
		Use(middlewares.Session()).
		Execute(handlers.SignInByOAuth())

	Expect(code).Equals(http.StatusTemporaryRedirect)
	location, _ := url.Parse(response.Header().Get("Location"))
	Expect(location.Query().Get("redirect_uri")).Equals("http://feedback.test/feedback/oauth/facebook/callback")
	claims, err := jwt.DecodeOAuthStateClaims(location.Query().Get("state"))
	Expect(err).IsNil()
	Expect(claims.Redirect).Equals("http://feedback.test/feedback/signup")
}

// A rejected redirect must fall back to Fider's home, not the root of the host.
func TestOAuthTokenHandler_SubPath_RejectedRedirectGoesHome(t *testing.T) {
	RegisterT(t)
	useSubPath(t)

	code, response := mock.NewSingleTenantServer().
		WithURL("http://feedback.test/feedback/oauth/facebook/token?redirect=http://evil.com/x&handoff=").
		OnTenant(mock.AvengersTenant).
		AddParam("provider", app.FacebookProvider).
		AddCookie(web.CookieSessionName, "MY_SESSION_ID").
		Use(middlewares.Session()).
		Execute(handlers.OAuthToken())

	Expect(code).Equals(http.StatusTemporaryRedirect)
	Expect(response.Header().Get("Location")).Equals("/feedback/")
}

// A relative redirect has to stay inside the prefix too, also once the browser resolves it.
func TestOAuthTokenHandler_SubPath_RelativeRedirect(t *testing.T) {
	RegisterT(t)
	useSubPath(t)

	for redirect, expected := range map[string]string{
		"/feedback":                              "/feedback",
		"/feedback/":                             "/feedback/",
		"/feedback?view=recent":                  "/feedback?view=recent",
		"/feedback/posts/1?a=b%26c&d=../":        "/feedback/posts/1?a=b%26c&d=../",
		"/feedback/a/../posts/1":                 "/feedback/a/../posts/1",
		"/":                                      "/feedback/",
		"/other":                                 "/feedback/",
		"/feedbackevil":                          "/feedback/",
		"/feedback/../other":                     "/feedback/",
		"/feedback/%2e%2E/other":                 "/feedback/",
		"/feedback/a%2fb/../../other":            "/feedback/",
		"http://feedback.test/feedback/../other": "/feedback/",
	} {
		code, response := mock.NewSingleTenantServer().
			WithURL("http://feedback.test/feedback/oauth/facebook/token?redirect="+url.QueryEscape(redirect)).
			OnTenant(mock.AvengersTenant).
			AddParam("provider", app.FacebookProvider).
			AddCookie(web.CookieSessionName, "MY_SESSION_ID").
			Use(middlewares.Session()).
			Execute(handlers.OAuthToken())

		Expect(code).Equals(http.StatusTemporaryRedirect)
		Expect(response.Header().Get("Location")).Equals(expected)
	}
}

func TestSignInByOAuthHandler_SubPath_OutsidePrefix(t *testing.T) {
	RegisterT(t)
	useSubPath(t)
	initOAuthWithMocks()

	for _, redirect := range []string{
		"http://feedback.test/other",
		"http://feedback.test/feedback/../other",
		"http://feedback.test/feedback/%2e%2e/other",
	} {
		code, _ := mock.NewSingleTenantServer().
			WithURL("http://feedback.test/feedback/oauth/facebook?redirect="+url.QueryEscape(redirect)).
			OnTenant(mock.AvengersTenant).
			AddParam("provider", app.FacebookProvider).
			AddCookie(web.CookieSessionName, "MY_SESSION_ID").
			Use(middlewares.Session()).
			Execute(handlers.SignInByOAuth())

		Expect(code).Equals(http.StatusForbidden)
	}
}
