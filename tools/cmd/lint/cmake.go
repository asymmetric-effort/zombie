package lint

import (
	"fmt"
	"path/filepath"
	"strings"
)

// cmakeIndent is the number of spaces of one level in a CMake file.
const cmakeIndent = 4

// cmakeModules has the CMake modules that the project can include, and the
// commands that each one defines.
var cmakeModules = map[string][]string{
	"FetchContent": {"fetchcontent_declare", "fetchcontent_makeavailable"},
	"GoogleTest":   {"gtest_add_tests", "gtest_discover_tests"},
}

// cmakePackages has the approved third-party packages of libcoffin by
// repository, and the license of each one.
var cmakePackages = map[string]string{
	"https://github.com/google/googletest.git": "BSD",
}

// cmakeBlocks maps the command that ends a block to the one that starts it.
var cmakeBlocks = map[string]string{
	"endif": "if", "endforeach": "foreach", "endwhile": "while",
	"endfunction": "function", "endmacro": "macro", "endblock": "block",
}

// cmakeOtherSources has the commands that get code from another place, which
// the license check cannot examine.
var cmakeOtherSources = map[string]bool{
	"find_package": true, "find_library": true, "externalproject_add": true, "add_subdirectory": true,
}

// checkCMake checks the syntax, commands, format and packages of CMake files.
func checkCMake(root string, files []string) []Failure {
	var sources []string
	for _, f := range files {
		if filepath.Base(f) == "CMakeLists.txt" || hasExtension(f, ".cmake") {
			sources = append(sources, f)
		}
	}
	if len(sources) == 0 {
		return nil
	}
	if failures := requireTools(sources[0], "cmake"); failures != nil {
		return failures
	}
	list, stderr, err := defaultCmdRunner(root, "cmake", "--help-command-list")
	if err != nil {
		return toolFailures(sources[0], "cmake", string(stderr), err)
	}
	known := map[string]bool{}
	for _, command := range strings.Fields(string(list)) {
		known[command] = true
	}

	var failures []Failure
	parsed := map[string][]cmakeCommand{}
	for _, f := range sources {
		data, problems := readText(root, f)
		var commands []cmakeCommand
		if problems == nil {
			commands, problems = parseCMake(f, data)
		}
		if problems != nil {
			failures = append(failures, problems...)
			continue
		}
		parsed[f] = commands
		for _, command := range parsed[f] {
			for _, name := range command.defines() {
				known[name] = true
			}
		}
	}
	for _, f := range sources {
		if commands, ok := parsed[f]; ok {
			failures = append(failures, checkCMakeCommands(f, commands, known)...)
		}
	}
	return failures
}

// defines returns the commands that a command makes available.
func (c cmakeCommand) defines() []string {
	if len(c.args) == 0 {
		return nil
	}
	switch strings.ToLower(c.name) {
	case "include":
		return cmakeModules[c.args[0]]
	case "function", "macro":
		return []string{strings.ToLower(c.args[0])}
	}
	return nil
}

// checkCMakeCommands checks the commands of one file.
func checkCMakeCommands(rel string, commands []cmakeCommand, known map[string]bool) []Failure {
	var failures []Failure
	fail := func(line int, message string) {
		failures = append(failures, Failure{File: rel, Line: line, Message: message})
	}
	var open []cmakeCommand
	names := map[string]bool{}
	for _, c := range commands {
		name := strings.ToLower(c.name)
		names[name] = true
		switch {
		case !known[name]:
			fail(c.line, "unknown CMake command "+c.name)
		case cmakeOtherSources[name]:
			fail(c.line, name+" adds code whose license lint cannot examine, use FetchContent")
		case name == "fetchcontent_declare":
			if problem := cmakePackageProblem(c.args); problem != "" {
				fail(c.line, problem)
			}
		}
		// The commands of modules have capital letters in their names.
		if !strings.HasPrefix(name, "fetchcontent_") && c.name != name {
			fail(c.line, "command "+c.name+" is not in lowercase")
		}

		level := len(open)
		if start, ok := cmakeBlocks[name]; ok {
			if len(open) == 0 || strings.ToLower(open[len(open)-1].name) != start {
				fail(c.line, name+" has no "+start)
			} else {
				open = open[:len(open)-1]
				level--
			}
		} else if (name == "else" || name == "elseif") && level > 0 {
			level--
		}
		if c.column != level*cmakeIndent {
			fail(c.line, fmt.Sprintf("wrong indentation: %d spaces, want %d", c.column, level*cmakeIndent))
		}
		for _, l := range c.lines {
			minimum := (level + 1) * cmakeIndent
			if l.end {
				minimum = level * cmakeIndent
			}
			if l.column < minimum || l.column%cmakeIndent != 0 || l.end && l.column != minimum {
				fail(l.number, fmt.Sprintf("wrong indentation: %d spaces, want %d", l.column, minimum))
			}
		}
		for _, start := range cmakeBlocks {
			if name == start {
				open = append(open, c)
			}
		}
	}
	for _, c := range open {
		fail(c.line, c.name+" has no end")
	}
	if filepath.Base(rel) == "CMakeLists.txt" {
		for _, required := range []string{"cmake_minimum_required", "project"} {
			if !names[required] {
				fail(1, "missing "+required+"()")
			}
		}
	}
	return failures
}

// cmakePackageProblem checks the arguments of FetchContent_Declare: the
// package is approved, and has an exact version.
func cmakePackageProblem(args []string) string {
	value := func(key string) string {
		for i, arg := range args {
			if arg == key && i+1 < len(args) {
				return args[i+1]
			}
		}
		return ""
	}
	repository, tag := value("GIT_REPOSITORY"), value("GIT_TAG")
	if _, ok := cmakePackages[repository]; !ok {
		return "third-party package is not approved: " + repository
	}
	if !exactVersion.MatchString(tag) {
		return "third-party package has no exact version: GIT_TAG " + tag
	}
	return ""
}

func init() {
	registerChecker("cmake", checkCMake)
}
