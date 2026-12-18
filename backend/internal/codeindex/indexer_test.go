package codeindex

import (
	"strings"
	"testing"
)

func TestAnalyzeGoBuildsSymbolsImportsCallsAndRoutes(t *testing.T) {
	files := []SourceFile{
		{Path:"internal/handler.go",BlobSHA:"blob-a",ContentSHA256:"hash-a",Content:[]byte(`package handler
import "net/http"
func Serve() { helper(); http.ListenAndServe(":8080", nil) }
func helper() {}
type Request struct { ID string }
`)},
	}
	result := Analyze(files)
	if len(result.Files) != 1 || len(result.Symbols) < 5 {
		t.Fatalf("unexpected indexed result: files=%d symbols=%d",len(result.Files),len(result.Symbols))
	}
	hasResolvedCall := false
	hasImport := false
	for _, edge := range result.Edges {
		if edge.RelationType=="CALLS" && edge.TargetRef=="helper" && edge.Resolution=="RESOLVED" {
			hasResolvedCall=true
		}
		if edge.RelationType=="IMPORTS" && edge.TargetRef=="net/http" {
			hasImport=true
		}
	}
	if !hasResolvedCall { t.Fatalf("expected local helper call to resolve: %#v",result.Edges) }
	if !hasImport { t.Fatalf("expected import edge: %#v",result.Edges) }
}

func TestAnalyzeVueAndTypeScriptStructure(t *testing.T) {
	files:=[]SourceFile{
		{Path:"src/views/Orders.vue",BlobSHA:"blob-vue",ContentSHA256:"hash-vue",Content:[]byte("<template><div/></template>
<script setup lang="ts">
import { getOrder } from "../api/orders";
function loadOrders() { return getOrder(); }
const saveOrder = async () => {};
</script>
")},
		{Path:"src/api/orders.ts",BlobSHA:"blob-ts",ContentSHA256:"hash-ts",Content:[]byte("export interface Order { id: string }
export const getOrder = () => fetch('/api/orders');
")},
	}
	result:=Analyze(files)
	kinds:=map[string]bool{}
	importFound:=false
	for _,symbol:=range result.Symbols{kinds[symbol.Kind]=true}
	for _,edge:=range result.Edges{if edge.RelationType=="IMPORTS"&&edge.TargetRef=="../api/orders"{importFound=true}}
	for _,kind:=range []string{"COMPONENT","FUNCTION","INTERFACE"}{if !kinds[kind]{t.Fatalf("expected %s symbol, got %#v",kind,kinds)}}
	if !importFound{t.Fatalf("expected Vue script import edge: %#v",result.Edges)}
	var loadLine int
	for _,s:=range result.Symbols{if s.Name=="loadOrders"{loadLine=s.LineStart}}
	if loadLine!=4{t.Fatalf("expected original .vue line 4, got %d",loadLine)}
}

func TestAnalyzeMarksGoParseErrorsAndUnsupportedFiles(t *testing.T) {
	result:=Analyze([]SourceFile{
		{Path:"broken.go",Content:[]byte("package main
func {")},
		{Path:"assets/icon.png",Content:[]byte{0,1,2}},
		{Path:"binary.vue",Content:[]byte{0xff,0xfe}},
	})
	if !result.Partial {t.Fatal("expected partial index result")}
	statuses:=map[string]string{}
	for _,file:=range result.Files{statuses[file.Path]=file.ParseStatus}
	if statuses["broken.go"]!="PARSE_ERROR"||statuses["binary.vue"]!="UNSUPPORTED"{
		t.Fatalf("unexpected parse statuses: %#v",statuses)
	}
	if strings.Contains(strings.Join(result.Warnings," "),"assets/icon.png"){
		t.Fatal("unsupported non-source extensions should be ignored")
	}
}
