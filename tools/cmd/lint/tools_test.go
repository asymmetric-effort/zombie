package lint

import (
	"archive/zip"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// clangFormatConfig is the .clang-format file of the repository.
func clangFormatConfig(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("../../../.clang-format")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// hideTool makes a program impossible to find.
func hideTool(t *testing.T, name string) {
	t.Helper()
	original := lookPath
	t.Cleanup(func() { lookPath = original })
	lookPath = func(file string) (string, error) {
		if file == name {
			return "", &exec.Error{Name: file, Err: exec.ErrNotFound}
		}
		return original(file)
	}
}

// brokenTool puts a program in front of PATH that fails, or that succeeds
// without any effect.
func brokenTool(t *testing.T, name string, code string) {
	t.Helper()
	dir := t.TempDir()
	writeSample(t, dir, "go.mod", "module broken\n\ngo 1.27\n")
	writeSample(t, dir, "main.go", "package main\n\nimport \"os\"\n\nfunc main() { os.Exit("+code+") }\n")
	command := exec.Command("go", "build", "-o", name, ".")
	command.Dir = dir
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// TestMissingTools verifies that a check that cannot run is a failure.
func TestMissingTools(t *testing.T) {
	tests := []struct {
		tool    string
		rel     string
		checker Checker
	}{
		{"protoc", "a.proto", checkProtobuf},
		{"clang-format", "a.proto", checkProtobuf},
		{"cmake", "a.cmake", checkCMake},
	}
	for _, test := range tests {
		t.Run(test.tool, func(t *testing.T) {
			hideTool(t, test.tool)
			compareFailures(t, test.rel, test.checker(t.TempDir(), []string{test.rel}), []string{"1: \"" + test.tool + "\": executable file not found"})
		})
	}
}

// TestGo verifies the Go checker.
func TestGo(t *testing.T) {
	check := func(name, content string, want ...string) {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeSample(t, root, "go.mod", "module a\n\ngo 1.27\n")
			writeSample(t, root, "b/a.go", content)
			compareFailures(t, "b/a.go", checkGo(root, []string{"go.mod", "b/a.go"}), want)
		})
	}
	check("valid", "package a\n")
	check("wrong format", "package a\n\nvar x  = 1\n", "3: not formatted by gofmt")
	check("syntax error", "package a\n\nfunc {\n", "3: invalid Go", "3: go vet: expected 'IDENT'")
	check("vet problem", "package a\n\nimport \"fmt\"\n\nfunc f() { fmt.Printf(\"%d\\n\", \"x\") }\n", "5: go vet: fmt.Printf format %d")
	check("type errors", "package a\n\nvar x int = \"a\"\n\nvar y int = \"b\"\n", "3: go vet: cannot use \"a\"")
	check("test for e2e", "//go:build e2e\n\npackage a\n\nvar x int = \"a\"\n", "5: go vet: cannot use")

	t.Run("no go.mod", func(t *testing.T) {
		root := t.TempDir()
		writeSample(t, root, "a.go", "package a\n")
		compareFailures(t, "go.mod", checkGo(root, []string{"a.go"}), []string{"1: go vet failed"})
	})
	t.Run("no Go files", func(t *testing.T) {
		compareFailures(t, "", checkGo(t.TempDir(), []string{"a.md"}), nil)
	})
	t.Run("missing file", func(t *testing.T) {
		compareFailures(t, "a.go", validateGoFormat(t.TempDir(), "a.go"), []string{"1: cannot read file"})
	})
}

// TestProtobuf verifies the protobuf checker with the real protoc.
func TestProtobuf(t *testing.T) {
	const start = "syntax = \"proto3\";\n\npackage a;\n\n"
	samples := []sample{
		{"valid", start + "enum GoodType {\n  GOOD_TYPE_NONE = 0;\n}\n\nmessage Good {\n  message Inner {}\n\n  map<string, Inner> field_a = 1;\n}\n\nservice Hub {\n  rpc Get(Good) returns (Good);\n}\n", nil},
		{"syntax error", start + "message A {\n  bytes a = ;\n}\n", []string{"6: protoc: Expected field number"}},
		{"unknown type", start + "message A {\n  B b = 1;\n}\n", []string{"6: protoc: \"B\" is not defined"}},
		{"proto2", "syntax = \"proto2\";\n\npackage a;\n", []string{"1: syntax is not proto3"}},
		{"message name", start + "message bad_name {}\n", []string{"5: name bad_name"}},
		{"field name", start + "message A {\n  bytes BadField = 1;\n}\n", []string{"6: name BadField"}},
		{"inner names", start + "message A {\n  message b {}\n\n  enum C {\n    D = 0;\n  }\n}\n", []string{"6: name b", "9: name D is not in UPPER_SNAKE_CASE with the prefix C_"}},
		{"service names", start + "message A {}\n\nservice hub {\n  rpc get(A) returns (A);\n}\n", []string{"7: name hub", "8: name get"}},
		{"format", start + "message A {\n    bytes a = 1;\n}\n", []string{"6: not formatted by clang-format"}},
	}
	for _, s := range samples {
		t.Run(s.name, func(t *testing.T) {
			root := t.TempDir()
			writeSample(t, root, ".clang-format", clangFormatConfig(t))
			writeSample(t, root, "p/a.proto", s.content)
			compareFailures(t, "p/a.proto", checkProtobuf(root, []string{"p/a.proto"}), s.want)
		})
	}
	t.Run("no .proto files", func(t *testing.T) {
		compareFailures(t, "", checkProtobuf(t.TempDir(), []string{"a.md"}), nil)
	})
	t.Run("missing file", func(t *testing.T) {
		compareFailures(t, "a.proto", checkProtobuf(t.TempDir(), []string{"a.proto"}), []string{"1: protoc:", "1: cannot read file"})
	})
	t.Run("invalid .clang-format", func(t *testing.T) {
		root := t.TempDir()
		writeSample(t, root, ".clang-format", "Bogus: 1\n")
		writeSample(t, root, "a.proto", start)
		if failures := checkClangFormat(root, "a.proto"); len(failures) == 0 {
			t.Error("no failure for an invalid configuration")
		}
	})
	t.Run("protoc has no effect", func(t *testing.T) {
		brokenTool(t, "protoc", "0")
		compareFailures(t, "a.proto", compileProto(t.TempDir(), "a.proto"), []string{"1: protoc: open"})
	})
	t.Run("protoc fails without output", func(t *testing.T) {
		brokenTool(t, "protoc", "3")
		compareFailures(t, "a.proto", compileProto(t.TempDir(), "a.proto"), []string{"1: protoc: exit status 3"})
	})
	t.Run("no temporary directory", func(t *testing.T) {
		t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
		compareFailures(t, "a.proto", compileProto(".", "a.proto"), []string{"1: protoc:"})
	})
	t.Run("invalid descriptors", func(t *testing.T) {
		// The second one is a set with one empty file, the third one is empty.
		for _, data := range []string{"\xff", "\x0a\x00\x0a\x00", ""} {
			compareFailures(t, "a.proto", checkDescriptors("a.proto", []byte(data)), []string{"1: protoc:"})
		}
	})
}

// TestCMake verifies the CMake checker.
func TestCMake(t *testing.T) {
	const declare = "include(FetchContent)\nFetchContent_Declare(\n    x\n    GIT_REPOSITORY "
	checkSamples(t, checkCMake, "a.cmake", []sample{
		{"valid", "# c\n#[[ block\n) ]]\nfunction(my_command a)\n    if(NOT \"${a}\" STREQUAL \"x\\\")\")\n        message([=[ ) ]=])\n    elseif((A) AND B)\n        message(a\\ b)\n    else()\n        message(\n            x\n                y\n        )\n    endif()\nendfunction()\n\nmy_command(a) # c\n", nil},
		{"empty", "", nil},
		{"unknown command", "set(a 1)\nbogus(a)\n", []string{"2: unknown CMake command bogus"}},
		{"module is not included", "gtest_discover_tests(a)\n", []string{"1: unknown CMake command"}},
		{"include without argument", "include()\n", nil},
		{"capital letters", "SET(a 1)\n", []string{"1: SET is not in lowercase"}},
		{"open parenthesis", "set(a 1)\n\nset(b\n    2\n", []string{"3: parenthesis has no end"}},
		{"extra parenthesis", "set(a 1)\n)\n", []string{"2: a command must start here"}},
		{"two commands", "set(a 1) set(b 1)\n", []string{"1: a command must start here"}},
		{"space before parenthesis", "set (a 1)\n", []string{"1: no parenthesis directly after set"}},
		{"open string", "set(a\n    \"b\n)\n", []string{"2: string has no end"}},
		{"open bracket", "set(a [[b\n)\n", []string{"1: bracket has no end"}},
		{"open comment", "set(a)\n#[[ b\n", []string{"2: bracket has no end"}},
		{"open comment in a command", "set(a\n    #[[ b\n", []string{"2: bracket has no end"}},
		{"tab", "if(a)\n\tset(a)\nendif()\n", []string{"2: tab character"}},
		{"open block", "if(a)\n    set(a 1)\n", []string{"1: if has no end"}},
		{"wrong end", "foreach(a b)\nendif()\nendforeach()\n", []string{"2: endif has no if", "2: wrong indentation"}},
		{"end without start", "endif()\n", []string{"1: endif has no if"}},
		{"wrong indentation", "if(a)\n  set(a 1)\nendif()\n", []string{"2: wrong indentation: 2 spaces, want 4"}},
		{"wrong argument", "set(a\n  b\n    )\n", []string{"2: wrong indentation: 2 spaces, want 4", "3: wrong indentation: 4 spaces, want 0"}},
		{"approved package", declare + "https://github.com/google/googletest.git\n    GIT_TAG v1.14.0\n)\n", nil},
		{"package without exact version", declare + "https://github.com/google/googletest.git\n    GIT_TAG main\n)\n", []string{"2: no exact version: GIT_TAG main"}},
		{"unknown package", declare + "https://example.com/x.git\n    GIT_TAG v1.0.0\n)\n", []string{"2: not approved: https://example.com/x.git"}},
		{"package without source", "include(FetchContent)\nFetchContent_Declare(x)\n", []string{"2: not approved"}},
		{"other source", "find_package(OpenSSL)\n", []string{"1: license lint cannot examine"}},
	})
	t.Run("CMakeLists.txt", func(t *testing.T) {
		root := t.TempDir()
		writeSample(t, root, "CMakeLists.txt", "cmake_minimum_required(VERSION 3.25)\n")
		compareFailures(t, "CMakeLists.txt", checkCMake(root, []string{"CMakeLists.txt"}), []string{"1: missing project()"})
	})
	t.Run("cmake fails", func(t *testing.T) {
		brokenTool(t, "cmake", "3")
		compareFailures(t, "a.cmake", checkCMake(t.TempDir(), []string{"a.cmake"}), []string{"1: cmake: exit status 3"})
	})
}

// Texts that identify a license.
const (
	textMIT = "Permission is hereby granted, free of charge, to any person\nobtaining a copy\n"
	textGPL = "GNU GENERAL PUBLIC LICENSE\nVersion 3\n"
)

// useModuleProxy makes a local module proxy that has example.com/a v1.0.0 with
// the given files, and returns a root directory whose go.mod requires it.
func useModuleProxy(t *testing.T, files map[string]string) string {
	t.Helper()
	proxy, root := t.TempDir(), t.TempDir()
	const versions = "example.com/a/@v/"
	writeSample(t, proxy, versions+"v1.0.0.info", `{"Version":"v1.0.0"}`)
	writeSample(t, proxy, versions+"v1.0.0.mod", "module example.com/a\n")
	archive, err := os.Create(filepath.Join(proxy, versions, "v1.0.0.zip"))
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(archive)
	for name, content := range files {
		file, err := writer.Create("example.com/a@v1.0.0/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(writer.Close(), archive.Close()); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOPROXY", "file://"+proxy)
	t.Setenv("GOSUMDB", "off")
	t.Setenv("GOMODCACHE", t.TempDir())
	t.Setenv("GOFLAGS", "-modcacherw")
	writeSample(t, root, "go.mod", "module x\n\ngo 1.27\n\nrequire example.com/a v1.0.0\n")
	return root
}

// TestLicenses verifies the license checker with the real go command.
func TestLicenses(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"permitted", map[string]string{"LICENSE": textMIT, "x/COPYING": "Apache License\n Version 2.0\n", "license.go": "package a\n"}, nil},
		{"GPL", map[string]string{"LICENSE": textGPL}, []string{"5: example.com/a has the forbidden license GPL in LICENSE"}},
		{"GPL in a directory", map[string]string{"LICENSE": textMIT, "x/LICENSE.txt": textGPL}, []string{"5: forbidden license GPL in x/LICENSE.txt"}},
		{"two licenses", map[string]string{"LICENSE": textMIT + textGPL}, []string{"5: forbidden license GPL"}},
		{"unknown", map[string]string{"LICENSE": "All rights reserved\n"}, []string{"5: unknown license in LICENSE"}},
		{"none", map[string]string{"a.go": "package a\n"}, []string{"5: has no license file"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			compareFailures(t, "go.mod", checkLicenses(useModuleProxy(t, test.files), nil), test.want)
		})
	}
	t.Run("module is not available", func(t *testing.T) {
		root := useModuleProxy(t, nil)
		writeSample(t, root, "go.mod", "module x\n\ngo 1.27\n\nrequire (\n\texample.com/b v1.0.0\n)\n")
		compareFailures(t, "go.mod", checkLicenses(root, nil), []string{"1: example.com/b@v1.0.0"})
	})
	t.Run("module has no content", func(t *testing.T) {
		root := useModuleProxy(t, nil)
		proxy := strings.TrimPrefix(os.Getenv("GOPROXY"), "file://")
		if err := os.Remove(filepath.Join(proxy, "example.com/a/@v/v1.0.0.zip")); err != nil {
			t.Fatal(err)
		}
		compareFailures(t, "go.mod", checkLicenses(root, nil), []string{"5: example.com/a cannot be examined"})
	})
	t.Run("invalid go.mod", func(t *testing.T) {
		root := t.TempDir()
		writeSample(t, root, "go.mod", "bogus\n")
		compareFailures(t, "go.mod", checkLicenses(root, nil), []string{"1: go mod download"})
	})
	t.Run("no go.mod", func(t *testing.T) {
		compareFailures(t, "go.mod", checkLicenses(t.TempDir(), nil), []string{"1: cannot read file"})
	})
	t.Run("unreadable license", func(t *testing.T) {
		dir := t.TempDir()
		writeSample(t, dir, "LICENSE", textMIT)
		if err := os.Chmod(filepath.Join(dir, "LICENSE"), 0); err != nil {
			t.Fatal(err)
		}
		if problems := licenseProblems(dir); len(problems) != 1 || !strings.Contains(problems[0], "permission denied") {
			t.Errorf("problems = %q", problems)
		}
	})
	t.Run("unreadable directory", func(t *testing.T) {
		if problems := licenseProblems(filepath.Join(t.TempDir(), "missing")); len(problems) != 1 {
			t.Errorf("problems = %q", problems)
		}
	})
}

// TestModuleVersions verifies the check for an exact version.
func TestModuleVersions(t *testing.T) {
	dir := t.TempDir()
	writeSample(t, dir, "LICENSE", textMIT)
	const pseudo = "v0.0.0-20260921155816-b14227669459"
	for _, test := range []struct {
		version  string
		indirect bool
		problems int
	}{{"v1.0.0", false, 0}, {"v4.0.0-rc.3", false, 0}, {pseudo, true, 0}, {pseudo, false, 1}, {"v1.2.4-0.20260921155816-b14227669459", false, 1}} {
		got := moduleProblems(goModule{Path: "a", Version: test.version, Dir: dir}, test.indirect)
		if len(got) != test.problems {
			t.Errorf("%s, indirect %v: problems = %q", test.version, test.indirect, got)
		}
	}
}
