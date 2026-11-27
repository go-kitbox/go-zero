package util

import (
	"fmt"
	"strings"

	"github.com/zeromicro/go-zero/tools/goctl/api/spec"
	goutil "github.com/zeromicro/go-zero/tools/goctl/util"
)

const (
	// PathPrefixTag is the key of the @server annotation holding the path prefix of a group.
	PathPrefixTag = "pathPrefix"

	// The tags telling where a member of a request is read from.
	PathTagKey   = "path"
	FormTagKey   = "form"
	HeaderTagKey = "header"
)

// RouteHandlerName returns the name of the client function of a route:
// the handler name without its Handler suffix, starting with a lower case letter.
func RouteHandlerName(route spec.Route) string {
	handler := goutil.Untitle(route.Handler)
	return strings.Replace(handler, "Handler", "", 1)
}

// RouteHasParams reports whether the request has members that are not part of
// the body, they are sent as the query string.
func RouteHasParams(route spec.Route) bool {
	ds, ok := route.RequestType.(spec.DefineStruct)
	if !ok {
		return false
	}

	return len(ds.Members) != len(ds.GetBodyMembers())
}

// RouteHasBody reports whether the request has body members.
func RouteHasBody(route spec.Route) bool {
	ds, ok := route.RequestType.(spec.DefineStruct)
	if !ok {
		return false
	}

	return len(route.RequestTypeName()) > 0 && len(ds.GetBodyMembers()) > 0
}

// RouteHasPath reports whether the request has members bound to path variables.
func RouteHasPath(route spec.Route) bool {
	return len(route.RequestTypeName()) > 0 && len(RouteTagMembers(route, PathTagKey)) > 0
}

// RouteHasHeader reports whether the request has members bound to headers.
func RouteHasHeader(route spec.Route) bool {
	return len(route.RequestTypeName()) > 0 && len(RouteTagMembers(route, HeaderTagKey)) > 0
}

// RouteTagMembers returns the members of the request bound to the given tag,
// for example apiutil.PathTagKey.
func RouteTagMembers(route spec.Route, tagKey string) []spec.Member {
	ds, ok := route.RequestType.(spec.DefineStruct)
	if !ok {
		return nil
	}

	return ds.GetTagMembers(tagKey)
}

// MemberTagName returns the name a member is bound to by the given tag,
// for example the path variable of a member tagged `path:"id"`.
func MemberTagName(member spec.Member, tagKey string) string {
	tags := member.Tags()
	if len(tags) == 0 || tags[0].Key != tagKey {
		return ""
	}

	return tags[0].Name
}

// RoutePath returns the path of a route as a template literal, the path
// variables are replaced by placeholders and the prefix of the group is applied.
func RoutePath(route spec.Route, group spec.Group) string {
	prefix := group.GetAnnotation(PathPrefixTag)

	routePath := route.Path
	if strings.Contains(routePath, ":") {
		pathSlice := strings.Split(routePath, "/")
		for i, part := range pathSlice {
			if strings.Contains(part, ":") {
				pathSlice[i] = fmt.Sprintf("${%s}", part[1:])
			}
		}
		routePath = strings.Join(pathSlice, "/")
	}
	if len(prefix) == 0 {
		return "`" + routePath + "`"
	}

	prefix = strings.TrimPrefix(prefix, `"`)
	prefix = strings.TrimSuffix(prefix, `"`)
	return fmt.Sprintf("`%s/%s`", prefix, strings.TrimPrefix(routePath, "/"))
}
