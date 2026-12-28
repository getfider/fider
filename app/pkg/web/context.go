package web

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/julienschmidt/httprouter"

	"strings"

	"github.com/getfider/fider/app"
	"github.com/getfider/fider/app/actions"
	"github.com/getfider/fider/app/models/dto"
	"github.com/getfider/fider/app/models/entity"
	"github.com/getfider/fider/app/pkg/dbx"
	"github.com/getfider/fider/app/pkg/env"
	"github.com/getfider/fider/app/pkg/errors"
	"github.com/getfider/fider/app/pkg/log"
	"github.com/getfider/fider/app/pkg/rand"
	"github.com/getfider/fider/app/pkg/validate"
	"github.com/getfider/fider/app/pkg/worker"
	"github.com/getfider/fider/app/services/blob"
)

// Map defines a generic map of type `map[string]any`
type Map map[string]any

// StringMap defines a map of type `map[string]string`
type StringMap map[string]string

// Props defines the data required to render rages
type Props struct {
	Title       string
	Description string
	Page        string
	Data        Map
}

// HTMLMimeType is the mimetype for HTML responses
var (
	PlainContentType     = "text/plain"
	HTMLContentType      = "text/html"
	JSONContentType      = "application/json"
	XMLContentType       = "application/xml"
	UTF8PlainContentType = PlainContentType + "; charset=utf-8"
	UTF8HTMLContentType  = HTMLContentType + "; charset=utf-8"
	UTF8XMLContentType   = XMLContentType + "; charset=utf-8"
	UTF8JSONContentType  = JSONContentType + "; charset=utf-8"
)

// CookieSessionName is the name of the cookie that holds the session ID
const CookieSessionName = "user_session_id"

// CookieAuthName is the name of the cookie that holds the Authentication Token
const CookieAuthName = "auth"

// CookieSignUpAuthName is the name of the cookie that holds the temporary Authentication Token
const CookieSignUpAuthName = "__signup_auth"

// Context shared between http pipeline
type Context struct {
	context.Context
	Response  Response
	Request   Request
	id        string
	sessionID string
	engine    *Engine
	params    StringMap
	tasks     []worker.Task
}

// NewContext creates a new web Context
func NewContext(engine *Engine, req *http.Request, rw http.ResponseWriter, params StringMap) *Context {
	contextID := rand.String(32)

	wrappedRequest := WrapRequest(req)

	ctx := context.WithValue(req.Context(), app.RequestCtxKey, wrappedRequest)

	ctx = log.WithProperties(ctx, dto.Props{
		log.PropertyKeyContextID: contextID,
		log.PropertyKeyTag:       "WEB",
	})

	return &Context{
		Context:  ctx,
		id:       contextID,
		engine:   engine,
		Request:  wrappedRequest,
		Response: Response{Writer: rw},
		params:   params,
		tasks:    make([]worker.Task, 0),
	}
}

// Engine returns main HTTP engine
func (c *Context) Engine() *Engine {
	return c.engine
}

// SessionID returns the current session ID
func (c *Context) SessionID() string {
	return c.sessionID
}

// SetSessionID sets the session ID on current context
func (c *Context) SetSessionID(id string) {
	c.sessionID = id
	c.Context = log.WithProperty(c.Context, log.PropertyKeySessionID, id)
}

// ContextID returns the unique id for this context
func (c *Context) ContextID() string {
	return c.id
}

// Commit everything that is pending on current context
func (c *Context) Commit() error {
	trx, ok := c.Value(app.TransactionCtxKey).(*dbx.Trx)
	if ok && trx != nil {
		if err := trx.Commit(); err != nil {
			return err
		}
	}

	for _, task := range c.tasks {
		c.engine.worker.Enqueue(task)
	}

	return nil
}

// Rollback everything that is pending on current context
func (c *Context) Rollback() {
	trx, ok := c.Value(app.TransactionCtxKey).(*dbx.Trx)
	if ok && trx != nil {
		trx.MustRollback()
	}
}

// Enqueue given task to be processed in background
func (c *Context) Enqueue(task worker.Task) {
	task.OriginContext = c
	c.tasks = append(c.tasks, task)
}

// Tenant returns current tenant
func (c *Context) Tenant() *entity.Tenant {
	tenant, ok := c.Value(app.TenantCtxKey).(*entity.Tenant)
	if ok {
		return tenant
	}
	return nil
}

// SetTenant update HTTP context with current tenant
func (c *Context) SetTenant(tenant *entity.Tenant) {
	if tenant != nil {
		c.Set(log.PropertyKeyTenantID, tenant.ID)
		c.Set(app.LocaleCtxKey, tenant.Locale)
	}
	c.Set(app.TenantCtxKey, tenant)
}

// Bind context values into given model
func (c *Context) Bind(i any) error {
	err := c.engine.binder.Bind(i, c)
	if err != nil {
		return errors.Wrap(err, "failed to bind request to model")
	}
	return nil
}

// BindTo context values into given model
func (c *Context) BindTo(i actions.Actionable) *validate.Result {
	err := c.engine.binder.Bind(i, c)
	if err != nil {
		if err == ErrContentTypeNotAllowed {
			return validate.Failed(err.Error())
		}
		return validate.Error(errors.Wrap(err, "failed to bind request to action"))
	}

	if v, ok := i.(actions.PreExecuteAction); ok {
		if err := v.OnPreExecute(c); err != nil {
			return validate.Error(err)
		}
	}

	if !i.IsAuthorized(c, c.User()) {
		return validate.Unauthorized()
	}

	return i.Validate(c, c.User())
}

// IsAuthenticated returns true if user is authenticated
func (c *Context) IsAuthenticated() bool {
	return c.Value(app.UserCtxKey) != nil
}

// IsAjax returns true if request is AJAX, i.e. the client asked for (Accept) or
// sent (Content-Type) JSON. It is only meant to pick the response format (JSON vs
// HTML page) and MUST NOT be used as a security or CSRF check: it matches on a
// substring of CORS-safelisted headers that any cross-origin page can send.
// See middlewares.CSRF() and GHSA-xjr8-w967-4xjq.
func (c *Context) IsAjax() bool {
	accept := c.Request.GetHeader("Accept")
	contentType := c.Request.GetHeader("Content-Type")
	return strings.Contains(accept, JSONContentType) || strings.Contains(contentType, JSONContentType)
}

// IsPageNavigation returns true when the request is a client-side page navigation
// (the frontend asks for the page payload as JSON instead of HTML)
func (c *Context) IsPageNavigation() bool {
	return c.Request.GetHeader("X-Fider-Navigation") != ""
}

// Unauthorized returns a 401 error response
func (c *Context) Unauthorized() error {
	if c.IsAjax() && !c.IsPageNavigation() {
		return c.JSON(http.StatusUnauthorized, Map{})
	}

	return c.Page(http.StatusUnauthorized, Props{
		Page:        "Error/Error401.page",
		Title:       "Unauthorized",
		Description: "You need to be authenticated to access this page.",
	})
}

// Forbidden returns a 403 error response
func (c *Context) Forbidden() error {
	if c.IsAjax() && !c.IsPageNavigation() {
		return c.JSON(http.StatusForbidden, Map{})
	}

	return c.Page(http.StatusForbidden, Props{
		Page:        "Error/Error403.page",
		Title:       "Forbidden",
		Description: "You do not have access to this page.",
	})
}

// NotFound returns a 404 error page
func (c *Context) NotFound() error {
	if c.IsAjax() && !c.IsPageNavigation() {
		return c.JSON(http.StatusNotFound, Map{})
	}

	return c.Page(http.StatusNotFound, Props{
		Page:        "Error/Error404.page",
		Title:       "Page Not Found",
		Description: "The link you clicked may be broken or the page may have been removed.",
	})
}

// Gone returns a 410 error page
func (c *Context) Gone() error {
	return c.Page(http.StatusGone, Props{
		Page:        "Error/Error410.page",
		Title:       "Expired",
		Description: "The link you clicked has expired.",
	})
}

// Failure returns a 500 page
func (c *Context) Failure(err error) error {
	err = errors.StackN(err, 1)
	cause := errors.Cause(err)

	if cause == context.Canceled {
		return nil
	}

	if cause == app.ErrNotFound || cause == blob.ErrNotFound || cause == blob.ErrInvalidKeyFormat {
		return c.NotFound()
	}

	if cause == app.ErrForbidden {
		return c.Forbidden()
	}

	if renderErr := c.Page(http.StatusInternalServerError, Props{
		Page:        "Error/Error500.page",
		Title:       "Shoot! Well, this is unexpected…",
		Description: "An error has occurred and we're working to fix the problem!",
	}); renderErr != nil {
		return renderErr
	}
	return err
}

// HandleValidation handles given validation result property to return 400 or 500
func (c *Context) HandleValidation(result *validate.Result) error {
	if result.Err != nil {
		return c.Failure(result.Err)
	}

	if !result.Authorized {
		return c.Forbidden()
	}

	return c.BadRequest(Map{
		"errors": result.Errors,
	})
}

// Attachment returns an attached file
func (c *Context) Attachment(fileName, contentType string, file []byte) error {
	c.Response.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", fileName))

	return c.Blob(http.StatusOK, contentType, file)
}

// Ok returns 200 OK with JSON result
func (c *Context) Ok(data any) error {
	return c.JSON(http.StatusOK, data)
}

// BadRequest returns 400 BadRequest with JSON result
func (c *Context) BadRequest(dict Map) error {
	return c.JSON(http.StatusBadRequest, dict)
}

// Page returns a page with given variables
func (c *Context) Page(code int, props Props) error {
	if c.IsAjax() {
		// Client-side navigation: same payload as #server-data, as JSON
		c.Response.Header().Add("Vary", "Accept, X-Fider-Navigation")
		return c.JSON(code, c.engine.renderer.PageData(code, props, c))
	}

	buf := new(bytes.Buffer)
	c.engine.renderer.Render(buf, code, props, c)

	return c.Blob(code, UTF8HTMLContentType, buf.Bytes())
}

// AddParam add a single param to route parameters list
func (c *Context) AddParam(name, value string) {
	c.params[name] = value
}

// User returns authenticated user
func (c *Context) User() *entity.User {
	user, ok := c.Value(app.UserCtxKey).(*entity.User)
	if ok {
		return user
	}
	return nil
}

// SetUser update HTTP context with current user
func (c *Context) SetUser(user *entity.User) {
	if user != nil {
		c.Context = log.WithProperty(c.Context, log.PropertyKeyUserID, user.ID)
	}
	c.Set(app.UserCtxKey, user)
}

// SetAuthenticatedByAPIKey marks the current user as authenticated with an API key
func (c *Context) SetAuthenticatedByAPIKey() {
	c.Set(app.APIKeyCtxKey, true)
}

// IsAuthenticatedByAPIKey returns true if the current user was authenticated with an API key
func (c *Context) IsAuthenticatedByAPIKey() bool {
	byAPIKey, _ := c.Value(app.APIKeyCtxKey).(bool)
	return byAPIKey && c.IsAuthenticated()
}

// AddCookie adds a cookie
func (c *Context) AddCookie(name, value string, expires time.Time) *http.Cookie {
	cookie := &http.Cookie{
		Name:     name,
		Value:    value,
		HttpOnly: true,
		Path:     "/",
		Expires:  expires,
		Secure:   c.Request.IsSecure,
		SameSite: http.SameSiteLaxMode,
	}
	http.SetCookie(&c.Response, cookie)
	return cookie
}

// RemoveCookie removes a cookie
func (c *Context) RemoveCookie(name string) {
	http.SetCookie(&c.Response, &http.Cookie{
		Name:     name,
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
		Expires:  time.Now().Add(-100 * time.Hour),
		Secure:   c.Request.IsSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

// BaseURL returns base URL
func (c *Context) BaseURL() string {
	if env.IsSingleHostMode() {
		return env.Config.BaseURL
	}
	return c.Request.BaseURL()
}

// BasePath returns the path prefix from BASE_URL for sub-path hosting.
// Returns "" when Fider is hosted at the domain root, or "/feedback" when
// hosted at example.com/feedback. Use this for building redirect paths.
func (c *Context) BasePath() string {
	if env.IsSingleHostMode() {
		u, err := url.Parse(env.Config.BaseURL)
		if err == nil {
			p := strings.TrimRight(u.Path, "/")
			if p != "" {
				return p
			}
		}
	}
	return ""
}

// QueryParam returns querystring parameter for given key
func (c *Context) QueryParam(key string) string {
	return c.Request.URL.Query().Get(key)
}

// QueryParamAsInt returns querystring parameter for given key
func (c *Context) QueryParamAsInt(key string) (int, error) {
	value := c.QueryParam(key)
	if value == "" {
		return 0, nil
	}
	intValue, err := strconv.Atoi(value)
	if err != nil {
		return 0, errors.Wrap(err, "failed to parse %s to integer", value)
	}
	return intValue, nil
}

func (c *Context) QueryParamAsBool(key string) (bool, error) {
	value := c.QueryParam(key)
	if value == "" {
		return false, nil
	}
	boolValue, err := strconv.ParseBool(value)
	if err != nil {
		return false, errors.Wrap(err, "failed to parse %s to boolean", value)
	}
	return boolValue, nil
}

// QueryParamAsArray returns querystring parameter for given key as an array
func (c *Context) QueryParamAsArray(key string) []string {
	param := c.QueryParam(key)
	if param != "" {
		return strings.Split(param, ",")
	}
	return []string{}
}

// Param returns parameter as string
func (c *Context) Param(name string) string {
	if c.params == nil {
		return ""
	}

	// The leading slash is removed because of https://github.com/julienschmidt/httprouter/issues/77
	return strings.TrimLeft(c.params[name], "/")
}

// ParamAsInt returns parameter as int
func (c *Context) ParamAsInt(name string) (int, error) {
	value := c.Param(name)
	intValue, err := strconv.Atoi(value)
	if err != nil {
		return 0, errors.Wrap(err, "failed to parse %s to integer", value)
	}
	return intValue, nil
}

// GetMatchedRoutePath returns the Matched Route name
func (c *Context) GetMatchedRoutePath() string {
	return "/" + c.Param(httprouter.MatchedRoutePathParam)
}

// Set saves data in the context.
func (c *Context) Set(key any, val any) {
	c.Context = context.WithValue(c.Context, key, val)
}

// String returns a text response with status code.
func (c *Context) String(code int, text string) error {
	return c.Blob(code, UTF8PlainContentType, []byte(text))
}

// XML returns a XML response with status code.
func (c *Context) XML(code int, text string) error {
	return c.Blob(code, UTF8XMLContentType, []byte(text))
}

// JSON returns a JSON response with status code.
func (c *Context) JSON(code int, i any) error {
	b, err := json.Marshal(i)
	if err != nil {
		return errors.Wrap(err, "failed to marshal response to JSON")
	}
	return c.Blob(code, UTF8JSONContentType, b)
}

// Image sends an image blob response with status code and content type.
func (c *Context) Image(contentType string, b []byte) error {
	if !strings.HasPrefix(contentType, "image/") {
		return c.Failure(errors.New("'%s' is not an image", c.Request.URL.String()))
	}
	return c.Blob(http.StatusOK, contentType, b)
}

// Blob sends a blob response with status code and content type.
func (c *Context) Blob(code int, contentType string, b []byte) error {
	if code >= 400 {
		c.Response.Header().Set("Cache-Control", "no-cache, no-store")
	}

	c.Response.Header().Set("Content-Type", contentType)
	c.Response.WriteHeader(code)

	// Don't write any body for HEAD requests
	if c.Request.Method == http.MethodHead {
		return nil
	}

	_, err := c.Response.Write(b)
	if err != nil {
		if isClientGone(err) {
			log.Debugf(c, "Client went away before response was written: @{URL} (@{Error})", dto.Props{
				"URL":   c.Request.URL.String(),
				"Error": err.Error(),
			})
			return nil
		}
		elapsed := time.Since(c.Request.StartTime)
		return errors.Wrap(err, "failed to write blob response: url=%s method=%s contentType=%s size=%d bytes status=%d elapsed=%dms",
			c.Request.URL.String(),
			c.Request.Method,
			contentType,
			len(b),
			code,
			elapsed.Milliseconds(),
		)
	}

	return nil
}

// NoContent sends a response with no body and a status code.
func (c *Context) NoContent(code int) error {
	if code >= 400 {
		c.Response.Header().Set("Cache-Control", "no-cache, no-store")
	}

	c.Response.WriteHeader(code)
	return nil
}

// Redirect the request to a provided URL
func (c *Context) Redirect(url string) error {
	c.Response.Header().Set("Cache-Control", "no-cache, no-store")
	c.Response.Header().Set("Location", url)
	c.Response.WriteHeader(http.StatusTemporaryRedirect)
	return nil
}

// RedirectTo redirects to a root-relative path, automatically prepending
// BasePath() for sub-path hosting. Callers pass natural paths (e.g. "/signin")
// instead of manually concatenating c.BasePath() + "/signin" at every site.
func (c *Context) RedirectTo(path string) error {
	return c.Redirect(c.BasePath() + path)
}

// PermanentRedirect the request to a provided URL
func (c *Context) PermanentRedirect(url string) error {
	c.Response.Header().Set("Cache-Control", "no-cache, no-store")
	c.Response.Header().Set("Location", url)
	c.Response.WriteHeader(http.StatusMovedPermanently)
	return nil
}

// SetCanonicalURL sets the canonical link on the HTTP Response Headers
func (c *Context) SetCanonicalURL(rawurl string) {
	u, err := url.Parse(rawurl)
	if err == nil {
		if u.Host == "" {
			baseURL, ok := c.Value("Canonical-BaseURL").(string)
			if !ok {
				baseURL = c.BaseURL()
			}
			if len(rawurl) > 0 && rawurl[0] != '/' {
				rawurl = "/" + rawurl
			}
			rawurl = baseURL + rawurl
		} else {
			c.Set("Canonical-BaseURL", u.Scheme+"://"+u.Host)
		}

		c.Set("Canonical-URL", rawurl)
	}
}

// TenantBaseURL returns base URL for a given tenant
func TenantBaseURL(ctx context.Context, tenant *entity.Tenant) string {
	if env.IsSingleHostMode() {
		return BaseURL(ctx)
	}

	request := ctx.Value(app.RequestCtxKey).(Request)
	address := request.URL.Scheme + "://"
	if tenant.CNAME != "" {
		address += tenant.CNAME
	} else {
		address += tenant.Subdomain + env.MultiTenantDomain()
	}

	if request.URL.Port() != "" {
		address += ":" + request.URL.Port()
	}

	return address
}

// AssetsURL return the full URL to a tenant-specific static asset
// It should always return an absolute URL
func AssetsURL(ctx context.Context, path string, a ...any) string {
	request := ctx.Value(app.RequestCtxKey).(Request)
	path = fmt.Sprintf(path, a...)

	if env.IsSingleHostMode() {
		if env.Config.CDN.Host != "" {
			return request.URL.Scheme + "://" + env.Config.CDN.Host + path
		}
		return BaseURL(ctx) + path
	}

	tenant, hasTenant := ctx.Value(app.TenantCtxKey).(*entity.Tenant)
	if env.Config.CDN.Host != "" && hasTenant {
		return request.URL.Scheme + "://" + tenant.Subdomain + "." + env.Config.CDN.Host + path
	}

	return BaseURL(ctx) + path
}

// LogoURL return the full URL to the tenant-specific logo URL
func LogoURL(ctx context.Context) string {
	tenant, hasTenant := ctx.Value(app.TenantCtxKey).(*entity.Tenant)
	if hasTenant && tenant.LogoBlobKey != "" {
		return AssetsURL(ctx, "/static/images/%s?size=200", tenant.LogoBlobKey)
	}
	return "https://login.fider.io/static/assets/logo.png"
}

// BaseURL return the base URL from given context
func BaseURL(ctx context.Context) string {
	if env.IsSingleHostMode() {
		return env.Config.BaseURL
	}

	request, ok := ctx.Value(app.RequestCtxKey).(Request)
	if ok {
		return request.BaseURL()
	}
	return ""
}

// OAuthBaseURL returns the OAuth base URL used for host-wide OAuth authentication
// For Single Tenant HostMode, BaseURL is the current BaseURL
// For Multi Tenant HostMode, BaseURL is //login.{HOST_DOMAIN}
func OAuthBaseURL(ctx context.Context) string {
	request := ctx.Value(app.RequestCtxKey).(Request)

	if env.IsSingleHostMode() {
		return BaseURL(ctx)
	}

	oauthBaseURL := request.URL.Scheme + "://login" + env.MultiTenantDomain()
	port := request.URL.Port()
	if port != "" {
		oauthBaseURL += ":" + port
	}
	return oauthBaseURL
}
