package world

import (
	"slices"
	"strings"

	"github.com/stirante/molang-go"
	"github.com/stirante/molang-go/ast"
	"github.com/stirante/molang-go/eval"
)

const maxCustomLightExpressionCost = 1 << 22

type customBlockLight struct {
	base  uint8
	rules []customLightRule
}

type customLightRule struct {
	program       *molang.Program
	names         map[float64]string
	literals      map[float64]string
	lowest, level uint8
}

func readCustomBlockLight(definition map[string]any, component, tag string, fallback uint8, states int, budget *int) customBlockLight {
	level := func(definition map[string]any) (uint8, bool) {
		components, _ := definition["components"].(map[string]any)
		light, _ := components[component].(map[string]any)
		value, ok := light[tag].(uint8)
		if !ok {
			return fallback, false
		}
		return min(value, 15), true
	}
	base, _ := level(definition)
	light := customBlockLight{base: base}
	permutations, _ := customBlockMaps(definition["permutations"], "permutations")
	for _, permutation := range permutations {
		value, present := level(permutation)
		if !present {
			continue
		}
		condition, _ := permutation["condition"].(string)
		rule := customLightRule{lowest: value, level: value}
		if cost := (len(condition) + 256) * states; len(condition) <= 1024 && cost <= *budget {
			*budget -= cost
			rule.program, rule.names, rule.literals = compileCustomLightCondition(condition)
		}
		if end := len(light.rules) - 1; rule.program == nil && end >= 0 && light.rules[end].program == nil {
			light.rules[end].lowest = min(light.rules[end].lowest, rule.lowest)
			light.rules[end].level = max(light.rules[end].level, rule.level)
			continue
		}
		light.rules = append(light.rules, rule)
	}
	return light
}

func compileCustomLightCondition(source string) (*molang.Program, map[float64]string, map[float64]string) {
	tree, err := molang.Parse(source)
	if err != nil || molang.CheckOps(tree, ast.NewOpSet(
		ast.OpLoop, ast.OpForEach, ast.OpPointer, ast.OpAssignment,
		ast.OpArrayVariable, ast.OpContextVariable, ast.OpEntityVariable, ast.OpTempVariable, ast.OpThis,
		ast.OpRandom, ast.OpRandomInteger, ast.OpDieRoll, ast.OpDieRollInteger,
	)) != nil {
		return nil, nil, nil
	}
	names := make(map[float64]string)
	literals := make(map[float64]string)
	valid := true
	ast.Walk(tree, func(node ast.Node) bool {
		if !valid {
			return false
		}
		if literal, ok := node.(*ast.StringLit); ok {
			valid = rememberLightString(literals, eval.InternString(literal.Value), literal.Value)
			return false
		}
		if id, ok := node.(*ast.Ident); ok && id.Namespace == ast.Query {
			valid = false
		}
		call, ok := node.(*ast.CallExpr)
		if !ok || call.Callee.Namespace != ast.Query {
			return valid
		}
		if !strings.EqualFold(call.Callee.Member, "block_state") || len(call.Args) != 1 {
			valid = false
			return false
		}
		name, ok := call.Args[0].(*ast.StringLit)
		if !ok {
			valid = false
			return false
		}
		id := eval.InternString(name.Value)
		valid = rememberLightString(names, id, name.Value)
		return false
	})
	if !valid {
		return nil, nil, nil
	}
	program, err := molang.CompileAST(tree)
	if err != nil {
		return nil, nil, nil
	}
	return program, names, literals
}

func rememberLightString(values map[float64]string, id float64, value string) bool {
	if previous, found := values[id]; found && previous != value {
		return false
	}
	values[id] = value
	return true
}

func (light customBlockLight) bounds(properties map[string]any) (minLevel, maxLevel uint8) {
	// Later matching permutations replace earlier components. Retain both
	// possibilities for any preceding condition we could not evaluate.
	lowest, highest := uint8(15), uint8(0)
	for _, rule := range slices.Backward(light.rules) {
		if rule.program == nil {
			lowest, highest = min(lowest, rule.lowest), max(highest, rule.level)
			continue
		}
		known := true
		var seenStrings map[float64]string
		context := molang.Context{QueryFuncs: map[string]molang.QueryFunc{
			"block_state": func(args []float64, _ *molang.Context) float64 {
				switch value := properties[rule.names[args[0]]].(type) {
				case bool:
					if value {
						return 1
					}
					return 0
				case uint8:
					return float64(value)
				case int32:
					return float64(value)
				case string:
					id := eval.InternString(value)
					if seenStrings == nil {
						seenStrings = make(map[float64]string)
					}
					literal, found := rule.literals[id]
					if (found && literal != value) || !rememberLightString(seenStrings, id, value) {
						known = false
					}
					return id
				default:
					known = false
					return 0
				}
			},
		}}
		match := rule.program.Run(&context) != 0
		if !known {
			lowest, highest = min(lowest, rule.lowest), max(highest, rule.level)
		} else if match {
			return min(lowest, rule.level), max(highest, rule.level)
		}
	}
	return min(lowest, light.base), max(highest, light.base)
}
