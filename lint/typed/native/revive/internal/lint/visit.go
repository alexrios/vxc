package lint

import "go/ast"

// VisitRule provides a per-file visitor and failure collector for a shared AST walk.
type VisitRule interface {
	Rule
	NewVisitor(file *File, args Arguments) (ast.Visitor, func() []Failure)
}

// RunVisitor walks the file with a single rule's visitor and collects its failures.
func RunVisitor(file *File, r VisitRule, args Arguments) []Failure {
	v, failures := r.NewVisitor(file, args)
	if v != nil {
		ast.Walk(v, file.AST)
	}
	if failures == nil {
		return nil
	}
	return failures()
}

type sharedVisitor struct {
	vs    []ast.Visitor
	child *sharedVisitor
}

func (s *sharedVisitor) Visit(node ast.Node) ast.Visitor {
	if node == nil {
		for _, v := range s.vs {
			v.Visit(nil)
		}
		return nil
	}
	var next []ast.Visitor
	for i, v := range s.vs {
		w := v.Visit(node)
		if next == nil && w != nil && w == v {
			continue
		}
		if next == nil {
			if s.child == nil || cap(s.child.vs) < len(s.vs) {
				s.child = &sharedVisitor{vs: make([]ast.Visitor, len(s.vs))}
			}
			next = s.child.vs[:i]
			copy(next, s.vs[:i])
		}
		if w != nil {
			next = append(next, w)
		}
	}
	if next == nil {
		return s
	}
	if len(next) == 0 {
		return nil
	}
	s.child.vs = next
	return s.child
}

func (f *File) applyRules(entries []Entry) [][]Failure {
	results := make([][]Failure, len(entries))
	collectors := make([]func() []Failure, len(entries))
	visitors := make([]ast.Visitor, 0, len(entries))
	for i, e := range entries {
		if e.MustExclude != nil && e.MustExclude(f.Name) {
			continue
		}
		r, ok := e.Rule.(VisitRule)
		if !ok {
			results[i] = e.Rule.Apply(f, e.Arguments)
			continue
		}
		v, collect := r.NewVisitor(f, e.Arguments)
		if v != nil {
			visitors = append(visitors, v)
		}
		collectors[i] = collect
	}
	if len(visitors) > 0 {
		ast.Walk(&sharedVisitor{vs: visitors}, f.AST)
	}
	for i, collect := range collectors {
		if collect != nil {
			results[i] = collect()
		}
	}
	return results
}
