package analyzers

import "golang.org/x/tools/go/ssa"

type dependencyKey struct {
	value  ssa.Value
	target ssa.Value
}

type dependencyChecker struct {
	memo     map[dependencyKey]bool
	visiting map[dependencyKey]struct{}
}

func newDependencyChecker() *dependencyChecker {
	return &dependencyChecker{
		memo:     make(map[dependencyKey]bool),
		visiting: make(map[dependencyKey]struct{}),
	}
}

func (c *dependencyChecker) dependsOnDepth(value ssa.Value, target ssa.Value, depth int) bool {
	if value == nil || target == nil || depth > maxDepth {
		return false
	}
	if value == target {
		return true
	}

	key := dependencyKey{value: value, target: target}
	if result, ok := c.memo[key]; ok {
		return result
	}
	if _, ok := c.visiting[key]; ok {
		return false
	}

	c.visiting[key] = struct{}{}
	result := false

	switch v := value.(type) {
	case *ssa.ChangeType:
		result = c.dependsOnDepth(v.X, target, depth+1)
	case *ssa.MakeInterface:
		result = c.dependsOnDepth(v.X, target, depth+1)
	case *ssa.TypeAssert:
		result = c.dependsOnDepth(v.X, target, depth+1)
	case *ssa.UnOp:
		result = c.dependsOnDepth(v.X, target, depth+1)
	case *ssa.FieldAddr:
		result = c.dependsOnDepth(v.X, target, depth+1)
	case *ssa.Field:
		result = c.dependsOnDepth(v.X, target, depth+1)
	case *ssa.IndexAddr:
		result = c.dependsOnDepth(v.X, target, depth+1) || c.dependsOnDepth(v.Index, target, depth+1)
	case *ssa.Index:
		result = c.dependsOnDepth(v.X, target, depth+1) || c.dependsOnDepth(v.Index, target, depth+1)
	case *ssa.Slice:
		if c.dependsOnDepth(v.X, target, depth+1) {
			result = true
			break
		}
		if v.Low != nil && c.dependsOnDepth(v.Low, target, depth+1) {
			result = true
			break
		}
		if v.High != nil && c.dependsOnDepth(v.High, target, depth+1) {
			result = true
			break
		}
		result = v.Max != nil && c.dependsOnDepth(v.Max, target, depth+1)
	case *ssa.Extract:
		result = c.dependsOnDepth(v.Tuple, target, depth+1)
	case *ssa.Phi:
		for _, edge := range v.Edges {
			if c.dependsOnDepth(edge, target, depth+1) {
				result = true
				break
			}
		}
	case *ssa.Call:
		if v.Call.Value != nil && c.dependsOnDepth(v.Call.Value, target, depth+1) {
			result = true
			break
		}
		for _, arg := range v.Call.Args {
			if c.dependsOnDepth(arg, target, depth+1) {
				result = true
				break
			}
		}
	}

	delete(c.visiting, key)
	c.memo[key] = result

	return result
}
