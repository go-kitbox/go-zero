package util

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zeromicro/go-zero/tools/goctl/api/spec"
	apiParser "github.com/zeromicro/go-zero/tools/goctl/pkg/parser/api/parser"
)

const routeAPI = `type Req {
	Name string ` + "`path:\"name\"`" + `
	Age int ` + "`form:\"age\"`" + `
	Token string ` + "`header:\"token\"`" + `
	Nick string ` + "`json:\"nick\"`" + `
}

type Body {
	Nick string ` + "`json:\"nick\"`" + `
}

@server(
	prefix: /api
)
service greet-api {
	@handler GreetHandler
	get /greet/from/:name(Req)
	@handler CreateHandler
	post /create(Body)
	@handler PingHandler
	get /ping
}
`

// parseRoutes returns the group of routeAPI and its routes by handler name,
// the parser does not keep the order of the declaration. Like the client
// generators, the prefix annotation is joined into the route paths first.
func parseRoutes(t *testing.T) (spec.Group, map[string]spec.Route) {
	t.Helper()

	api, err := apiParser.Parse("route.api", routeAPI)
	require.NoError(t, err)
	api.Service = api.Service.JoinPrefix()
	require.Len(t, api.Service.Groups, 1)

	group := api.Service.Groups[0]
	routes := make(map[string]spec.Route, len(group.Routes))
	for _, route := range group.Routes {
		routes[route.Handler] = route
	}
	return group, routes
}

func TestRouteHelpers(t *testing.T) {
	group, routes := parseRoutes(t)

	tests := []struct {
		name    string
		route   spec.Route
		handler string
		path    string
		// what the client function of the route takes
		params, body, header, pathVars bool
	}{
		{
			name: "query, body, headers and a path variable", route: routes["GreetHandler"],
			handler: "greet", path: "`/api/greet/from/${name}`",
			params: true, body: true, header: true, pathVars: true,
		},
		{
			name: "body only", route: routes["CreateHandler"],
			handler: "create", path: "`/api/create`",
			body: true,
		},
		{
			name: "no request at all", route: routes["PingHandler"],
			handler: "ping", path: "`/api/ping`",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.handler, RouteHandlerName(tt.route))
			assert.Equal(t, tt.path, RoutePath(tt.route, group))
			assert.Equal(t, tt.params, RouteHasParams(tt.route), "query parameters")
			assert.Equal(t, tt.body, RouteHasBody(tt.route), "body")
			assert.Equal(t, tt.header, RouteHasHeader(tt.route), "headers")
			assert.Equal(t, tt.pathVars, RouteHasPath(tt.route), "path variables")
		})
	}
}

func TestRouteTagMembers(t *testing.T) {
	_, routes := parseRoutes(t)

	pathMembers := RouteTagMembers(routes["GreetHandler"], PathTagKey)
	if assert.Len(t, pathMembers, 1) {
		assert.Equal(t, "name", MemberTagName(pathMembers[0], PathTagKey))
		// the member is not bound to a header, so there is no name for that tag.
		assert.Equal(t, "", MemberTagName(pathMembers[0], HeaderTagKey))
	}

	headerMembers := RouteTagMembers(routes["GreetHandler"], HeaderTagKey)
	if assert.Len(t, headerMembers, 1) {
		assert.Equal(t, "token", MemberTagName(headerMembers[0], HeaderTagKey))
	}
	// the body has json members only, and a route without request has no members.
	assert.Empty(t, RouteTagMembers(routes["CreateHandler"], PathTagKey))
	assert.Empty(t, RouteTagMembers(routes["PingHandler"], PathTagKey))
}

func TestRoutePath(t *testing.T) {
	api, err := apiParser.Parse("route.api", `service greet-api {
	@handler OneHandler
	get /a/:id/b/:name
	@handler TwoHandler
	get /plain
}
`)
	if !assert.NoError(t, err) {
		return
	}

	group := api.Service.Groups[0]
	// every path variable becomes a placeholder, a path without them is kept as it is.
	assert.Equal(t, "`/a/${id}/b/${name}`", RoutePath(group.Routes[0], group))
	assert.Equal(t, "`/plain`", RoutePath(group.Routes[1], group))
	// without a prefix annotation the group does not change the path.
	assert.Equal(t, "", group.GetAnnotation(PathPrefixTag))
}
