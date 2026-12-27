package lint

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Patterns of the names in a .proto file.
var (
	protoTypeName  = regexp.MustCompile(`^([A-Z][a-z0-9]*)+$`)
	protoFieldName = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)
	protoWordStart = regexp.MustCompile(`([a-z0-9])([A-Z])`)
)

// toolLine matches a problem that protoc or Clang reports.
var toolLine = regexp.MustCompile(`^(.+?):(\d+):\d+: (.*)$`)

// checkProtobuf checks .proto files with protoc and clang-format, and checks
// their names.
func checkProtobuf(root string, files []string) []Failure {
	var protos []string
	for _, f := range files {
		if hasExtension(f, ".proto") {
			protos = append(protos, f)
		}
	}
	if len(protos) == 0 {
		return nil
	}
	if failures := requireTools(protos[0], "protoc", "clang-format"); failures != nil {
		return failures
	}
	var failures []Failure
	for _, f := range protos {
		failures = append(failures, compileProto(root, f)...)
		failures = append(failures, checkClangFormat(root, f)...)
	}
	return failures
}

// compileProto compiles a file with protoc and checks the result.
func compileProto(root, rel string) []Failure {
	dir, err := os.MkdirTemp("", "zombie-lint-")
	if err != nil {
		return []Failure{fileFailure(rel, "protoc: "+err.Error())}
	}
	defer os.RemoveAll(dir)

	output := filepath.Join(dir, "descriptors")
	_, stderr, err := defaultCmdRunner(root, "protoc", "-I", ".", "--include_imports", "--include_source_info",
		"--descriptor_set_out="+output, rel)
	if err != nil {
		return toolFailures(rel, "protoc", string(stderr), err)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		return []Failure{fileFailure(rel, "protoc: "+err.Error())}
	}
	return checkDescriptors(rel, data)
}

// toolFailures converts the output of a tool that failed into failures. A line
// without a position belongs to the file rel.
func toolFailures(rel, tool, output string, err error) []Failure {
	var failures []Failure
	for line := range strings.Lines(output) {
		line = strings.TrimSpace(line)
		if match := toolLine.FindStringSubmatch(line); match != nil {
			number, _ := strconv.Atoi(match[2])
			failures = append(failures, Failure{File: match[1], Line: max(number, 1), Message: tool + ": " + match[3]})
		} else if line != "" {
			failures = append(failures, fileFailure(rel, tool+": "+line))
		}
	}
	if failures == nil {
		return []Failure{fileFailure(rel, tool+": "+err.Error())}
	}
	return failures
}

// checkDescriptors checks the names in the compiled file rel.
func checkDescriptors(rel string, data []byte) []Failure {
	var set descriptorpb.FileDescriptorSet
	if err := proto.Unmarshal(data, &set); err != nil {
		return []Failure{fileFailure(rel, "protoc: "+err.Error())}
	}
	files, err := protodesc.NewFiles(&set)
	if err != nil {
		return []Failure{fileFailure(rel, "protoc: "+err.Error())}
	}
	file, err := files.FindFileByPath(filepath.ToSlash(rel))
	if err != nil {
		return []Failure{fileFailure(rel, "protoc: "+err.Error())}
	}

	p := &protoNames{file: file, rel: rel}
	if file.Syntax() != protoreflect.Proto3 {
		p.failures = append(p.failures, fileFailure(rel, "syntax is not proto3"))
	}
	p.messages(file.Messages())
	p.enums(file.Enums())
	for i := range file.Services().Len() {
		service := file.Services().Get(i)
		p.check(service, protoTypeName, "CamelCase")
		for j := range service.Methods().Len() {
			p.check(service.Methods().Get(j), protoTypeName, "CamelCase")
		}
	}
	return p.failures
}

// protoNames collects the failures of the names in one file.
type protoNames struct {
	file     protoreflect.FileDescriptor
	rel      string
	failures []Failure
}

// check compares the name of a descriptor with a pattern.
func (p *protoNames) check(d protoreflect.Descriptor, pattern *regexp.Regexp, style string) {
	if !pattern.MatchString(string(d.Name())) {
		p.failures = append(p.failures, Failure{
			File:    p.rel,
			Line:    p.file.SourceLocations().ByDescriptor(d).StartLine + 1,
			Message: "name " + string(d.Name()) + " is not in " + style,
		})
	}
}

// messages checks messages, and the fields and types in them.
func (p *protoNames) messages(messages protoreflect.MessageDescriptors) {
	for i := range messages.Len() {
		message := messages.Get(i)
		// The compiler makes the entry message of a map field.
		if message.IsMapEntry() {
			continue
		}
		p.check(message, protoTypeName, "CamelCase")
		for j := range message.Fields().Len() {
			p.check(message.Fields().Get(j), protoFieldName, "lower_snake_case")
		}
		p.messages(message.Messages())
		p.enums(message.Enums())
	}
}

// enums checks enums. The values share one scope with the enum, so each has
// the name of the enum as its prefix.
func (p *protoNames) enums(enums protoreflect.EnumDescriptors) {
	for i := range enums.Len() {
		enum := enums.Get(i)
		p.check(enum, protoTypeName, "CamelCase")
		prefix := strings.ToUpper(protoWordStart.ReplaceAllString(string(enum.Name()), "${1}_${2}")) + "_"
		pattern := regexp.MustCompile("^" + prefix + "[A-Z0-9]+(_[A-Z0-9]+)*$")
		for j := range enum.Values().Len() {
			p.check(enum.Values().Get(j), pattern, "UPPER_SNAKE_CASE with the prefix "+prefix)
		}
	}
}

// checkClangFormat compares a file with the result of clang-format, which uses
// the .clang-format file of the repository.
func checkClangFormat(root, rel string) []Failure {
	data, failures := readText(root, rel)
	if failures != nil {
		return failures
	}
	formatted, stderr, err := defaultCmdRunner(root, "clang-format", "--style=file", "--fallback-style=none", rel)
	if err != nil {
		return toolFailures(rel, "clang-format", string(stderr), err)
	}
	if string(formatted) != string(data) {
		return []Failure{{File: rel, Line: firstDifference(data, formatted), Message: "file not formatted by clang-format"}}
	}
	return nil
}

func init() {
	registerChecker("protobuf", checkProtobuf)
}
