package jsgen

import (
	"errors"
	"fmt"
	"strings"

	"github.com/zeromicro/go-zero/tools/goctl/api/spec"
	"github.com/zeromicro/go-zero/tools/goctl/util"
)

const (
	formTagKey   = "form"
	headerTagKey = "header"

	// packagePrefix names the types in the JSDoc comments of the api file,
	// where the types are imported as a namespace.
	packagePrefix = "components."
)

// buildTypes generates the JSDoc typedefs describing the types, one block per
// type, separated by an empty line.
func buildTypes(types []spec.Type) (string, error) {
	var blocks []string
	for _, tp := range types {
		lines, err := typeLines(tp)
		if err != nil {
			return "", err
		}
		if len(lines) > 0 {
			blocks = append(blocks, strings.Join(lines, "\n"))
		}
	}
	return strings.Join(blocks, "\n\n"), nil
}

// typeLines describes a type: the type itself, then the types of the query
// parameters and of the headers of a request, when it has any.
func typeLines(tp spec.Type) ([]string, error) {
	definedType, ok := tp.(spec.DefineStruct)
	if !ok {
		return nil, errors.New("no members of type " + tp.Name())
	}

	name := util.Title(tp.Name())
	properties, err := memberLines(tp, "")
	if err != nil {
		return nil, err
	}

	lines := append([]string{"/**", " * @typedef {Object} " + name}, properties...)
	lines = append(lines, " */")

	if len(definedType.GetNonBodyMembers()) == 0 {
		return lines, nil
	}

	parameters, err := tagMemberLines(tp, formTagKey)
	if err != nil {
		return nil, err
	}
	lines = append(lines, "", "/**", " * @typedef {Object} "+name+"Params")
	lines = append(lines, parameters...)
	lines = append(lines, " */")

	if len(definedType.GetTagMembers(headerTagKey)) > 0 {
		headers, err := tagMemberLines(tp, headerTagKey)
		if err != nil {
			return nil, err
		}
		lines = append(lines, "", "/**", " * @typedef {Object} "+name+"Headers")
		lines = append(lines, headers...)
		lines = append(lines, " */")
	}

	return lines, nil
}

// memberLines describes the body members of a type, prefix is the path of the
// members inside a nested structure.
func memberLines(tp spec.Type, prefix string) ([]string, error) {
	switch v := tp.(type) {
	case spec.DefineStruct:
		var lines []string
		for _, member := range v.GetBodyMembers() {
			if member.IsInline {
				nested, err := memberLines(member.Type, prefix)
				if err != nil {
					return nil, err
				}
				lines = append(lines, nested...)
				continue
			}

			properties, err := propertyLines(member, prefix)
			if err != nil {
				return nil, err
			}
			lines = append(lines, properties...)
		}
		return lines, nil
	case spec.PointerType:
		return memberLines(v.Type, prefix)
	default:
		return nil, fmt.Errorf("type %s not supported", tp.Name())
	}
}

// tagMemberLines describes the members of a type bound to the given tag.
func tagMemberLines(tp spec.Type, tagKey string) ([]string, error) {
	switch v := tp.(type) {
	case spec.DefineStruct:
		var lines []string
		for _, member := range v.GetTagMembers(tagKey) {
			if member.IsInline {
				nested, err := tagMemberLines(member.Type, tagKey)
				if err != nil {
					return nil, err
				}
				lines = append(lines, nested...)
				continue
			}

			properties, err := propertyLines(member, "")
			if err != nil {
				return nil, err
			}
			lines = append(lines, properties...)
		}
		return lines, nil
	case spec.PointerType:
		return tagMemberLines(v.Type, tagKey)
	default:
		return nil, fmt.Errorf("type %s not supported", tp.Name())
	}
}

// propertyLines describes a member, and the members of a nested structure:
// JSDoc has no inline structure type, they are described by their path.
func propertyLines(member spec.Member, prefix string) ([]string, error) {
	name, err := member.GetPropertyName()
	if err != nil {
		return nil, err
	}

	var lines []string
	ty := "Object"
	if _, nested := member.Type.(spec.NestedStruct); nested {
		nestedLines, err := memberLines(member.Type, prefix+name+".")
		if err != nil {
			return nil, err
		}
		lines = nestedLines
	} else {
		if ty, err = goTypeToJs(member.Type, false); err != nil {
			return nil, err
		}
		if enums := member.GetEnumOptions(); enums != nil {
			// a value among a few, for example ('red'|'green')
			enums = append([]string(nil), enums...)
			if ty == "string" {
				for i := range enums {
					enums[i] = "'" + enums[i] + "'"
				}
			}
			ty = "(" + strings.Join(enums, "|") + ")"
		}
	}

	if member.IsOptional() || member.IsOmitEmpty() {
		name = "[" + name + "]"
	}

	var docs []string
	for _, doc := range member.Docs {
		docs = append(docs, " * "+strings.TrimSpace(doc))
	}

	property := " * @property {" + ty + "} " + prefix + name + commentOf(member)
	// the members of a nested structure follow the property naming it.
	return append(append(docs, property), lines...), nil
}

// commentOf returns the comment of a member as it is written after a property.
func commentOf(member spec.Member) string {
	comment := strings.TrimSpace(strings.TrimPrefix(member.GetComment(), "//"))
	if len(comment) == 0 {
		return ""
	}
	return " // " + comment
}

// goTypeToJs returns the JSDoc type of a Go type. fromPacket tells whether the
// defined types are referenced through the namespace they are imported as in
// the api file, in the file of the types themselves they are not.
func goTypeToJs(tp spec.Type, fromPacket bool) (string, error) {
	switch v := tp.(type) {
	case spec.DefineStruct:
		return addPrefix(tp, fromPacket), nil
	case spec.PrimitiveType:
		jsType, ok := primitiveJsType(tp.Name())
		if !ok {
			return "", errors.New("unsupported primitive type " + tp.Name())
		}
		return jsType, nil
	case spec.MapType:
		valueType, err := goTypeToJs(v.Value, fromPacket)
		if err != nil {
			return "", err
		}
		return "Object<string, " + valueType + ">", nil
	case spec.ArrayType:
		if tp.Name() == "[]byte" {
			return "Blob", nil
		}
		valueType, err := goTypeToJs(v.Value, fromPacket)
		if err != nil {
			return "", err
		}
		return "Array<" + valueType + ">", nil
	case spec.InterfaceType:
		return "*", nil
	case spec.PointerType:
		return goTypeToJs(v.Type, fromPacket)
	}

	return "", errors.New("unsupported type " + tp.Name())
}

func addPrefix(tp spec.Type, fromPacket bool) string {
	if fromPacket {
		return packagePrefix + util.Title(tp.Name())
	}
	return util.Title(tp.Name())
}

func primitiveJsType(tp string) (string, bool) {
	switch tp {
	case "string":
		return "string", true
	case "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64",
		"float", "float32", "float64":
		return "number", true
	case "bool":
		return "boolean", true
	case "[]byte":
		return "Blob", true
	case "interface{}":
		return "*", true
	}
	return "", false
}
