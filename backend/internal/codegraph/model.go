package codegraph

import "time"

type SnapshotSummary struct {
	SnapshotID    string
	RepositoryID  string
	CommitSHA     string
	TreeSHA       string
	ParserVersion string
	Status        string
	TypeCheckedPackages int
	CreatedAt     time.Time
	Files         int
	Symbols       int
	Edges         int
}

type Symbol struct {
	ID            string
	Key           string
	Kind          string
	Name          string
	QualifiedName string
	Path          string
	Language      string
	LineStart     int
	LineEnd       int
	Signature     string
}

type Edge struct {
	ID                 string
	RelationType       string
	SourceName         string
	SourceQualifiedName string
	SourcePath         string
	TargetName         string
	TargetQualifiedName string
	TargetPath         string
	TargetRef          string
	ResolutionStatus   string
	LineNumber         int
}

type Page[T any] struct {
	Items  []T
	Total  int
	Limit  int
	Offset int
}

type CallChain struct {
	Root      Symbol
	Nodes     []Symbol
	Edges     []Edge
	MaxDepth  int
	MaxNodes  int
	Truncated bool
}
