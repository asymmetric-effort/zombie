package lint

import (
	"regexp"
	"strings"
)

// exactVersion matches a version tag or the full hash of a commit.
var exactVersion = regexp.MustCompile(`^(v?\d+\.\d+(\.\d+)*|[0-9a-f]{40})$`)

// Patterns of the elements of the CMake language.
var (
	cmakeName        = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*`)
	cmakeBracketOpen = regexp.MustCompile(`^\[(=*)\[`)
	cmakeQuoted      = regexp.MustCompile(`^"(?:[^"\\]|\\[\s\S])*"`)
	cmakeUnquoted    = regexp.MustCompile(`^(?:[^\s()#"\\]|\\.)(?:[^\s()#\\]|\\.)*`)
)

// cmakeCommand is one command of a CMake file.
type cmakeCommand struct {
	name   string
	line   int
	column int
	args   []string
	// lines has the lines after the first one that start with an argument or
	// with the closing parenthesis.
	lines []cmakeLine
}

// cmakeLine is the start of a line inside a command.
type cmakeLine struct {
	number int
	column int
	end    bool
}

// cmakeParser has the state of the parser of one file.
type cmakeParser struct {
	rel      string
	data     []byte
	rest     string
	commands []cmakeCommand
}

// parseCMake returns the commands of a CMake file. It stops at the first
// syntax error.
func parseCMake(rel string, data []byte) ([]cmakeCommand, []Failure) {
	p := &cmakeParser{rel: rel, data: data, rest: string(data)}
	for {
		if failure := p.skipSpace(); failure != nil {
			return p.commands, failure
		}
		if p.rest == "" {
			return p.commands, nil
		}
		if failure := p.command(); failure != nil {
			return p.commands, failure
		}
	}
}

// offset returns the position of the parser.
func (p *cmakeParser) offset() int {
	return len(p.data) - len(p.rest)
}

// position returns the line and the column of the parser, and whether only
// spaces come before it on the line.
func (p *cmakeParser) position() (line, column int, first bool) {
	before := string(p.data[:p.offset()])
	before = before[strings.LastIndexByte(before, '\n')+1:]
	return lineAt(p.data, p.offset()), len(before), strings.TrimLeft(before, " ") == ""
}

// fail returns a failure at the position of the parser.
func (p *cmakeParser) fail(message string) []Failure {
	return []Failure{{File: p.rel, Line: lineAt(p.data, p.offset()), Message: "invalid CMake: " + message}}
}

// skipSpace skips white space and comments.
func (p *cmakeParser) skipSpace() []Failure {
	for {
		p.rest = strings.TrimLeft(p.rest, " \n")
		switch {
		case strings.HasPrefix(p.rest, "\t"):
			return p.fail("tab character found (use spaces)")
		case !strings.HasPrefix(p.rest, "#"):
			return nil
		}
		if cmakeBracketOpen.MatchString(p.rest[1:]) {
			p.rest = p.rest[1:]
			if _, failure := p.bracket(); failure != nil {
				return failure
			}
			continue
		}
		_, after, _ := strings.Cut(p.rest, "\n")
		p.rest = after
	}
}

// bracket reads a bracket argument or the content of a bracket comment.
func (p *cmakeParser) bracket() (string, []Failure) {
	open := cmakeBracketOpen.FindStringSubmatch(p.rest)
	content, after, found := strings.Cut(p.rest[len(open[0]):], "]"+open[1]+"]")
	if !found {
		return "", p.fail("bracket has no end")
	}
	p.rest = after
	return content, nil
}

// command reads one command with its arguments.
func (p *cmakeParser) command() []Failure {
	line, column, first := p.position()
	name := cmakeName.FindString(p.rest)
	if name == "" || !first {
		return p.fail("a command must start here")
	}
	p.rest = p.rest[len(name):]
	if !strings.HasPrefix(p.rest, "(") {
		return p.fail("no parenthesis directly after " + name)
	}
	start := *p
	c := cmakeCommand{name: name, line: line, column: column}
	for depth := 0; ; {
		if failure := p.skipSpace(); failure != nil {
			return failure
		}
		if p.rest == "" {
			return start.fail("parenthesis has no end")
		}
		number, column, first := p.position()
		if first && number != line {
			c.lines = append(c.lines, cmakeLine{number, column, p.rest[0] == ')' && depth == 1})
		}
		switch {
		case p.rest[0] == '(':
			depth++
			p.rest = p.rest[1:]
		case p.rest[0] == ')':
			depth--
			p.rest = p.rest[1:]
			if depth == 0 {
				p.commands = append(p.commands, c)
				return nil
			}
		default:
			arg, failure := p.argument()
			if failure != nil {
				return failure
			}
			c.args = append(c.args, arg)
		}
	}
}

// argument reads one argument.
func (p *cmakeParser) argument() (string, []Failure) {
	if cmakeBracketOpen.MatchString(p.rest) {
		return p.bracket()
	}
	if quoted := cmakeQuoted.FindString(p.rest); quoted != "" {
		p.rest = p.rest[len(quoted):]
		return quoted[1 : len(quoted)-1], nil
	}
	if unquoted := cmakeUnquoted.FindString(p.rest); unquoted != "" {
		p.rest = p.rest[len(unquoted):]
		return unquoted, nil
	}
	return "", p.fail("string has no end or wrong escape")
}
