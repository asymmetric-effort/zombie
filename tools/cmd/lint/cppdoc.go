package lint

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// maxParameters is the largest number of parameters for which the check can
// compare the comment of a function with its declaration.
const maxParameters = 8

// declarationQueries selects the declarations that need a comment, and the
// definitions that a header must not have. The compiler finds them, so a
// template or a macro cannot hide them.
//
// The compiler makes each function with "= default" constexpr if it can, so
// the queries exempt only constexpr functions that have a body.
const declarationQueries = `set traversal IgnoreUnlessSpelledInSource
set bind-root false
set output diag
enable output print
let ours isExpansionInFileMatching("/libcoffin/(include|src|test)/")
let header isExpansionInFileMatching("/libcoffin/(test/)?include/")
let macro anyOf(isExpandedFromMacro("TEST"), isExpandedFromMacro("TEST_F"))
let written unless(anyOf(macro, isImplicit(), hasName("TestBody")))
match cxxRecordDecl(ours, macro, isDefinition()).bind("test")
match tagDecl(ours, isDefinition(), unless(macro), unless(cxxRecordDecl(isLambda()))).bind("type")
match enumDecl(ours, unless(isScoped()), unless(isExpansionInFileMatching("/libcoffin/include/coffin/coffin.h"))).bind("plain")
match typedefNameDecl(ours).bind("type")
match fieldDecl(ours, unless(macro)).bind("property")
match varDecl(ours, unless(macro), hasParent(recordDecl())).bind("property")
match functionDecl(ours, written).bind("function")
match functionDecl(ours, written, unless(isDeleted()), unless(returns(voidType())), unless(cxxConstructorDecl()), unless(cxxDestructorDecl())).bind("result")
match functionDecl(ours, written, isDefinition(), hasDescendant(cxxThrowExpr())).bind("throws")
match functionDecl(header, isDefinition(), unless(isImplicit()), unless(isDeleted()), unless(allOf(isConstexpr(), unless(isDefaulted()))), unless(hasParent(functionTemplateDecl()))).bind("definition")
match varDecl(header, hasGlobalStorage(), isDefinition(), unless(isConstexpr())).bind("definition")
`

// Patterns for the output of clang-query and for Doxygen comments.
var (
	bindingPlace = regexp.MustCompile(`^(/[^:]+):(\d+):(\d+): note: "(\w+)" binds here$`)
	bindingText  = regexp.MustCompile(`^Binding for "(\w+)":$`)
	// declarationPrefix is a line of a declaration before the place that the
	// compiler reports.
	declarationPrefix = regexp.MustCompile(`^\s*(?:template\b|\[\[)`)
	lastWord          = regexp.MustCompile(`\w+$`)
	nameTag           = regexp.MustCompile(`@name[ \t]+(\S.*)`)
	briefTag          = regexp.MustCompile(`@brief[ \t]+\S`)
	paramTag          = regexp.MustCompile(`@param(?:\[[a-z,]+\])?[ \t]+(\w+)[ \t]+\S`)
	returnTag         = regexp.MustCompile(`@return[ \t]+\S`)
	throwsTag         = regexp.MustCompile(`@throws[ \t]+\S`)
	copyrightTag      = regexp.MustCompile(`@copyright[ \t]+\S`)
)

// errNotChecked means that clang-query reported a problem, so its matches can be
// incomplete.
var errNotChecked = errors.New("the declarations were not checked")

// place is the position of a declaration.
type place struct {
	file         string
	line, column int
}

// declaration is what clang-query reports about the declaration at one place.
type declaration struct {
	kind       string // "test", "type", "property" or "function"
	parameters []string
	result     bool // it returns a value
	throws     bool // its body has a throw expression
	definition bool // it is a definition that a header must not have
	plain      bool // it is an enum without class, outside the C interface
}

// buildQueries returns the full input for clang-query. It has one query for
// each position of a parameter.
func buildQueries() string {
	var queries strings.Builder
	queries.WriteString(declarationQueries)
	for i := range maxParameters + 1 {
		fmt.Fprintf(&queries, "match functionDecl(ours, written, hasParameter(%d, parmVarDecl().bind(\"parameter\"))).bind(\"function\")\n", i)
	}
	return queries.String()
}

// checkDeclarations checks the Doxygen comments of all C++ files, and that
// headers have no definitions.
func checkDeclarations(root, build string, sources, units []string) []Failure {
	queries := filepath.Join(build, "declarations.query")
	if err := os.WriteFile(queries, []byte(buildQueries()), 0o600); err != nil {
		return []Failure{fileFailure(sources[0], err.Error())}
	}
	found := make([]map[place]*declaration, len(units))
	failures := eachParallel(sources, func(f string) []Failure { return checkFileComment(root, f) })
	failures = append(failures, eachParallel(units, func(f string) []Failure {
		stdout, stderr, err := defaultCmdRunner(root, clangQuery, "-p", build, "-f", queries, f)
		if err != nil || len(stderr) != 0 {
			// The output has all matches, so report only the problems.
			return diagnostics(root, f, "clang-query", nil, stderr, errors.Join(err, errNotChecked))
		}
		found[slices.Index(units, f)] = parseDeclarations(root, string(stdout))
		return nil
	})...)
	if len(failures) != 0 {
		return failures
	}
	all := map[place]*declaration{}
	for _, declarations := range found {
		for where, d := range declarations {
			all[where] = d
		}
	}
	return checkComments(root, all)
}

// parseDeclarations reads the output of clang-query. Each match has the place
// of each binding first, and then the text of each binding.
func parseDeclarations(root, output string) map[place]*declaration {
	declarations := map[place]*declaration{}
	var current *declaration
	binding := ""
	for line := range strings.Lines(output) {
		line = strings.TrimSuffix(line, "\n")
		if binding == "parameter" {
			name, _, _ := strings.Cut(line, " = ")
			current.parameters = append(current.parameters, lastWord.FindString(name))
		}
		binding = ""
		if match := bindingText.FindStringSubmatch(line); match != nil {
			binding = match[1]
			continue
		}
		match := bindingPlace.FindStringSubmatch(line)
		if match == nil || match[4] == "parameter" {
			continue
		}
		where := place{file: relativeTo(root, match[1])}
		where.line, _ = strconv.Atoi(match[2])
		where.column, _ = strconv.Atoi(match[3])
		if declarations[where] == nil {
			declarations[where] = &declaration{kind: "function"}
		}
		current = declarations[where]
		switch match[4] {
		case "result":
			current.result = true
		case "throws":
			current.throws = true
		case "plain":
			current.plain = true
		case "definition":
			current.definition = true
		default:
			current.kind = match[4]
		}
	}
	return declarations
}

// checkComments compares each declaration with the comment before it.
func checkComments(root string, declarations map[place]*declaration) []Failure {
	files := map[string][]string{}
	throwing := map[string]bool{}
	var failures []Failure
	for where := range declarations {
		if files[where.file] == nil {
			data, err := os.ReadFile(filepath.Join(root, where.file))
			if err != nil {
				return []Failure{fileFailure(where.file, err.Error())}
			}
			files[where.file] = strings.Split(string(data), "\n")
		}
	}
	for where, d := range declarations {
		if d.throws && d.kind == "function" {
			throwing[signature(where, d, commentBefore(files[where.file], where.line))] = true
		}
	}
	for where, d := range declarations {
		comment := commentBefore(files[where.file], where.line)
		problems := commentProblems(d, comment, declarationText(files[where.file], where))
		if d.kind == "function" && throwing[signature(where, d, comment)] && !throwsTag.MatchString(comment) {
			problems = append(problems, "the comment has no @throws, but the function throws an exception")
		}
		if d.plain {
			problems = append(problems, "use enum class: only the C interface needs a plain enum")
		}
		if d.definition {
			problems = append(problems, "definition in a header: move it to the .cpp file")
		}
		for _, problem := range problems {
			failures = append(failures, Failure{File: where.file, Line: where.line, Message: problem})
		}
	}
	slices.SortFunc(failures, func(a, b Failure) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Message, b.Message))
	})
	return failures
}

// signature identifies a function in a header and in the .cpp file with the
// same name.
func signature(where place, d *declaration, comment string) string {
	stem := strings.TrimSuffix(filepath.Base(where.file), filepath.Ext(where.file))
	return fmt.Sprintf("%s %s%q", stem, declaredName(comment), d.parameters)
}

// declaredName returns the value of @name in a comment.
func declaredName(comment string) string {
	match := nameTag.FindStringSubmatch(comment)
	if match == nil {
		return ""
	}
	return strings.TrimSpace(match[1])
}

// commentBefore returns the Doxygen comment that ends directly before a line.
func commentBefore(lines []string, line int) string {
	end := line - 1
	for end > 0 && declarationPrefix.MatchString(lines[end-1]) {
		end--
	}
	start := end
	for start > 0 && strings.HasPrefix(strings.TrimSpace(lines[start-1]), "/// ") {
		start--
	}
	if start == end && end > 0 && strings.HasSuffix(lines[end-1], "*/") {
		for start > 0 && !strings.Contains(lines[start], "/*") {
			start--
		}
		if !strings.HasPrefix(strings.TrimSpace(lines[start]), "/**") {
			return ""
		}
	}
	return strings.Join(lines[start:end], "\n")
}

// declarationText returns a declaration without its body.
func declarationText(lines []string, where place) string {
	text := strings.Join(lines[where.line-1:], "\n")[where.column-1:]
	if end := strings.IndexAny(text, "{;"); end >= 0 {
		text = text[:end]
	}
	return text
}

// commentProblems returns what is wrong with the comment of a declaration.
func commentProblems(d *declaration, comment, text string) []string {
	if comment == "" {
		return []string{d.kind + " has no Doxygen comment"}
	}
	var problems []string
	if name := declaredName(comment); name == "" {
		problems = append(problems, "the comment has no @name")
	} else if !regexp.MustCompile(`(^|\W)` + regexp.QuoteMeta(name) + `(\W|$)`).MatchString(text) {
		problems = append(problems, fmt.Sprintf("@name %s is not the name of the %s", name, d.kind))
	}
	if !briefTag.MatchString(comment) {
		problems = append(problems, "the comment has no @brief")
	}
	if len(d.parameters) > maxParameters {
		problems = append(problems, fmt.Sprintf("the function has more than %d parameters", maxParameters))
	}
	var documented []string
	for _, match := range paramTag.FindAllStringSubmatch(comment, -1) {
		documented = append(documented, match[1])
		if !slices.Contains(d.parameters, match[1]) {
			problems = append(problems, fmt.Sprintf("@param %s is not a parameter", match[1]))
		}
	}
	for _, parameter := range d.parameters {
		if parameter != "" && !slices.Contains(documented, parameter) {
			problems = append(problems, fmt.Sprintf("the comment has no @param %s", parameter))
		}
	}
	if documented := returnTag.MatchString(comment); documented != d.result {
		if documented {
			problems = append(problems, "the comment has @return, but nothing is returned")
		} else {
			problems = append(problems, "the comment has no @return")
		}
	}
	return problems
}

// checkFileComment checks the Doxygen comment at the start of a file.
func checkFileComment(root, f string) []Failure {
	data, err := os.ReadFile(filepath.Join(root, f))
	if err != nil {
		return []Failure{fileFailure(f, err.Error())}
	}
	header, _, found := strings.Cut(string(data), "*/")
	if !found || !strings.HasPrefix(header, "/**\n") {
		return []Failure{{File: f, Line: 1, Message: "the file does not start with a Doxygen comment"}}
	}
	var failures []Failure
	if !strings.Contains(header, " * @file "+filepath.Base(f)+"\n") {
		failures = append(failures, Failure{File: f, Line: 1, Message: "the file comment has no @file " + filepath.Base(f)})
	}
	if !copyrightTag.MatchString(header) {
		failures = append(failures, Failure{File: f, Line: 1, Message: "the file comment has no @copyright"})
	}
	return failures
}
