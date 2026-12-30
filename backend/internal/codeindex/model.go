package codeindex

const ParserVersion = "go-ast-go-types-v5+sql-operation-analysis-v1+protobuf-grpc-contract-v1+frontend-api-lexical-scan-v2+vue-router-component-links-v1+frontend-api-call-graph-v1+vue-api-helper-links-v1+frontend-function-api-ownership-v1+frontend-local-function-calls-v1+frontend-unmodeled-callback-scope-filter-v1+frontend-imported-function-call-links-v1"

type SourceFile struct {
	Path          string
	BlobSHA       string
	ContentSHA256 string
	Content       []byte
}

type FileRecord struct {
	Path          string
	BlobSHA       string
	ContentSHA256 string
	Language      string
	SizeBytes     int64
	ParseStatus   string
}

type Symbol struct {
	Key           string
	FilePath      string
	Kind          string
	Name          string
	QualifiedName string
	Language      string
	LineStart     int
	LineEnd       int
	Signature     string
	Metadata      map[string]any
}

type Edge struct {
	SourceKey    string
	TargetKey    string
	RelationType string
	TargetRef    string
	Resolution   string
	LineNumber   int
	Metadata     map[string]any
}

type Result struct {
	ParserVersion string
	Files         []FileRecord
	Symbols       []Symbol
	Edges         []Edge
	Warnings      []string
	TypeCheckedPackages int
	Partial       bool
}
