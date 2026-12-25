// Package yamlschema validates zombie.yaml files against the schema
// defined in ROADMAP.md. It is used by both "zombie dev lint" and
// "zombie plan" / "zombie apply".
//
// The package implements its own lightweight YAML parser because the
// project does not use a third-party YAML library. The parser handles
// the subset of YAML that zombie.yaml uses: scalar key-value pairs,
// sequences and nested mappings with consistent two-space indentation.
package yamlschema
