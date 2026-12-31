package swagger

import (
	"github.com/go-openapi/spec"
	apiSpec "github.com/zeromicro/go-zero/tools/goctl/api/spec"
)

func propertiesFromType(ctx Context, tp apiSpec.Type) (spec.SchemaProperties, []string) {
	var (
		properties     = map[string]spec.Schema{}
		requiredFields []string
	)
	switch val := tp.(type) {
	case apiSpec.PointerType:
		return propertiesFromType(ctx, val.Type)
	case apiSpec.DefineStruct, apiSpec.NestedStruct:
		rangeMemberAndDo(ctx, val, func(tag *apiSpec.Tags, required bool, member apiSpec.Member) {
			var (
				jsonTagString                      = member.Name
				minimum, maximum                   *float64
				exclusiveMinimum, exclusiveMaximum bool
				example, defaultValue              any
				enum                               []any
			)
			pathTag, _ := tag.Get(tagPath)
			if pathTag != nil {
				return
			}
			formTag, _ := tag.Get(tagForm)
			if formTag != nil {
				return
			}
			headerTag, _ := tag.Get(tagHeader)
			if headerTag != nil {
				return
			}

			jsonTag, _ := tag.Get(tagJson)
			if jsonTag != nil {
				jsonTagString = jsonTag.Name
				minimum, maximum, exclusiveMinimum, exclusiveMaximum = rangeValueFromOptions(jsonTag.Options)
				example = exampleValueFromOptions(ctx, jsonTag.Options, member.Type)
				defaultValue = defValueFromOptions(ctx, jsonTag.Options, member.Type)
				enum = enumsValueFromOptions(jsonTag.Options)
			}

			if required {
				requiredFields = append(requiredFields, jsonTagString)
			}

			schema := spec.Schema{
				SwaggerSchemaProps: spec.SwaggerSchemaProps{
					Example: example,
				},
				SchemaProps: spec.SchemaProps{
					Description:          formatComment(member.Comment),
					Type:                 typeFromGoType(ctx, member.Type),
					Default:              defaultValue,
					Maximum:              maximum,
					ExclusiveMaximum:     exclusiveMaximum,
					Minimum:              minimum,
					ExclusiveMinimum:     exclusiveMinimum,
					Enum:                 enum,
					AdditionalProperties: mapFromGoType(ctx, member.Type),
				},
			}

			switch sampleTypeFromGoType(ctx, member.Type) {
			case swaggerTypeArray:
				schema.Items = itemsFromGoType(ctx, member.Type)
			case swaggerTypeObject:
				p, r := propertiesFromType(ctx, member.Type)
				schema.Properties = p
				schema.Required = r
				// For objects with useDefinitions, set $ref at schema level
				if ctx.UseDefinitions {
					structName, containsStruct := containsStruct(member.Type)
					if containsStruct {
						schema.SchemaProps.Ref = spec.MustCreateRef(getRefName(structName))
					}
				}
			default:
				// For non-array, non-object types, apply useDefinitions logic
				if ctx.UseDefinitions {
					structName, containsStruct := containsStruct(member.Type)
					if containsStruct {
						schema.SchemaProps.Ref = spec.MustCreateRef(getRefName(structName))
					}
				}
			}

			properties[jsonTagString] = schema
		})
	}

	return properties, requiredFields
}

// containsStruct returns the name of the struct that tp is or points to.
// Arrays and maps are not unwrapped, their $ref belongs to the element schema.
func containsStruct(tp apiSpec.Type) (string, bool) {
	switch val := tp.(type) {
	case apiSpec.PointerType:
		return containsStruct(val.Type)
	case apiSpec.DefineStruct:
		return val.RawName, true
	default:
		return "", false
	}
}

// refFromGoType returns a schema with only the $ref of the struct,
// or nil if tp is not a struct or useDefinitions is off.
func refFromGoType(ctx Context, tp apiSpec.Type) *spec.Schema {
	if !ctx.UseDefinitions {
		return nil
	}
	structName, ok := containsStruct(tp)
	if !ok {
		return nil
	}
	return &spec.Schema{
		SchemaProps: spec.SchemaProps{
			Ref: spec.MustCreateRef(getRefName(structName)),
		},
	}
}

func getRefName(typeName string) string {
	return "#/definitions/" + typeName
}
