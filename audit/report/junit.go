package report

import (
	"encoding/xml"
	"fmt"
	"io"
	"slices"
	"strings"
)

type junitSuites struct {
	XMLName  xml.Name     `xml:"testsuites"`
	Name     string       `xml:"name,attr"`
	Tests    int          `xml:"tests,attr"`
	Failures int          `xml:"failures,attr"`
	Errors   int          `xml:"errors,attr"`
	Skipped  int          `xml:"skipped,attr"`
	Time     string       `xml:"time,attr"`
	Suites   []junitSuite `xml:"testsuite"`
}

type junitSuite struct {
	Name     string      `xml:"name,attr"`
	Tests    int         `xml:"tests,attr"`
	Failures int         `xml:"failures,attr"`
	Errors   int         `xml:"errors,attr"`
	Skipped  int         `xml:"skipped,attr"`
	Time     string      `xml:"time,attr"`
	Cases    []junitCase `xml:"testcase"`
}

type junitCase struct {
	Name      string        `xml:"name,attr"`
	Classname string        `xml:"classname,attr"`
	Time      string        `xml:"time,attr"`
	Failure   *junitMessage `xml:"failure,omitempty"`
	Skipped   *junitMessage `xml:"skipped,omitempty"`
	Flaky     *junitMessage `xml:"flakyFailure,omitempty"`
}

type junitMessage struct {
	Message string `xml:"message,attr"`
	Type    string `xml:"type,attr"`
	Body    string `xml:",chardata"`
}

type junitEntry struct {
	ms int64
	c  junitCase
}

// WriteJUnit writes the run as JUnit XML, one testsuite per package: a failure per finding and per survived mutant; full detail adds passing and skipped mutants.
func WriteJUnit(w io.Writer, r *Report, opts RenderOptions) error {
	view := opts.Apply(r)
	bySuite := map[string]*junitSuite{}
	suiteMS := map[string]int64{}
	var names []string
	for _, e := range junitEntries(view, opts.Detail == DetailFull) {
		pkg := e.c.Classname
		s, ok := bySuite[pkg]
		if !ok {
			s = &junitSuite{Name: pkg}
			bySuite[pkg] = s
			names = append(names, pkg)
		}
		s.Cases = append(s.Cases, e.c)
		s.Tests++
		if e.c.Failure != nil {
			s.Failures++
		}
		if e.c.Skipped != nil {
			s.Skipped++
		}
		suiteMS[pkg] += e.ms
	}
	slices.Sort(names)
	out := junitSuites{Name: "vxaudit"}
	var totalMS int64
	for _, n := range names {
		s := bySuite[n]
		s.Time = seconds(suiteMS[n])
		totalMS += suiteMS[n]
		out.Suites = append(out.Suites, *s)
		out.Tests += s.Tests
		out.Failures += s.Failures
		out.Skipped += s.Skipped
	}
	out.Time = seconds(totalMS)
	if _, err := io.WriteString(w, xml.Header); err != nil {
		return err
	}
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	if err := enc.Encode(out); err != nil {
		return fmt.Errorf("write junit: %w", err)
	}
	_, err := io.WriteString(w, "\n")
	return err
}

func junitEntries(r *Report, full bool) []junitEntry {
	out := junitTests(r)
	for _, f := range r.Findings {
		pkg := packageOf(r.Root, "", f.File)
		out = append(out, junitEntry{c: junitCase{
			Name:      fmt.Sprintf("%s %s:%d", f.Rule, relPath(r.Root, f.File), f.Line),
			Classname: pkg,
			Failure:   &junitMessage{Message: f.Message, Type: f.Rule, Body: strings.TrimSpace(f.Hint + "\n" + f.Evidence)},
		}})
	}
	if r.Mutation == nil {
		return out
	}
	for i := range r.Mutation.Mutants {
		m := &r.Mutation.Mutants[i]
		c := junitCase{
			Name:      fmt.Sprintf("mutant %d %s %s:%d", m.ID, m.Function, relPath(r.Root, m.File), m.Line),
			Classname: packageOf(r.Root, m.Package, m.File),
		}
		switch {
		case m.Status == Survived:
			c.Failure = &junitMessage{
				Message: "survived: " + m.Function,
				Type:    string(Survived),
				Body:    "covered by: " + strings.Join(m.Covering, ", "),
			}
		case !full:
			continue
		case m.Status == Killed:
		default:
			c.Skipped = &junitMessage{Message: string(m.Status), Type: string(m.Status)}
		}
		out = append(out, junitEntry{ms: m.RunMS, c: c})
	}
	for i := range out {
		out[i].c.Time = seconds(out[i].ms)
	}
	return out
}

func seconds(ms int64) string {
	return fmt.Sprintf("%.3f", float64(ms)/1000)
}

func junitTests(r *Report) []junitEntry {
	if r.Run == nil {
		return nil
	}
	var out []junitEntry
	for _, p := range r.Run.Packages {
		if p.BuildErr != "" {
			out = append(out, junitEntry{c: junitCase{Name: "build", Classname: p.Path, Failure: &junitMessage{Message: "build failed", Type: "build", Body: p.BuildErr}}})
		}
		for _, t := range p.Tests {
			ms := int64(t.Seconds * 1000)
			c := junitCase{Name: t.Name, Classname: p.Path, Time: seconds(ms)}
			msg := &junitMessage{Message: fmt.Sprintf("%s after %d attempts", t.Status, t.Attempts), Type: t.Status}
			switch t.Status {
			case "fail":
				msg.Body = p.Output
				c.Failure = msg
			case "skip":
				c.Skipped = msg
			case "flaky":
				c.Flaky = msg
			}
			out = append(out, junitEntry{ms: ms, c: c})
		}
	}
	return out
}
