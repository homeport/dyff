// Copyright © 2026 The Homeport Team
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to deal
// in the Software without restriction, including without limitation the rights
// to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
// copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in
// all copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
// OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
// THE SOFTWARE.

package dyff

import (
	"testing"

	"github.com/gonvenience/ytbx"
	yamlv3 "go.yaml.in/yaml/v3"
)

func TestEmbeddedDocumentEntryPathValidation(t *testing.T) {
	configMap := `{apiVersion: v1, kind: ConfigMap, metadata: {name: x}, data: {"config.yaml": "port: 8080"}}`
	named := func(name string) ytbx.PathElement { return ytbx.PathElement{Idx: -1, Name: name} }
	resource := ytbx.PathElement{Idx: -1, Key: "resource", Name: "v1/ConfigMap/x"}

	cases := []struct {
		name  string
		input string
		path  ytbx.Path
		want  bool
	}{
		{name: "nil root"},
		{name: "invalid document index", input: configMap, path: ytbx.Path{DocumentIdx: 1, PathElements: []ytbx.PathElement{named("data"), named("config.yaml")}}},
		{name: "short path", input: configMap, path: ytbx.Path{PathElements: []ytbx.PathElement{named("data")}}},
		{name: "indexed first element", input: configMap, path: ytbx.Path{PathElements: []ytbx.PathElement{{Idx: 0}, named("data"), named("config.yaml")}}},
		{name: "index in tail", input: configMap, path: ytbx.Path{PathElements: []ytbx.PathElement{named("data"), {Idx: 0}}}},
		{name: "non-document field", input: configMap, path: ytbx.Path{PathElements: []ytbx.PathElement{named("other"), named("config.yaml")}}},
		{name: "non-document extension", input: configMap, path: ytbx.Path{PathElements: []ytbx.PathElement{named("data"), named("config.txt")}}},
		{name: "document root without one node", input: "", path: ytbx.Path{PathElements: []ytbx.PathElement{named("data"), named("config.yaml")}}},
		{name: "nil owner", path: ytbx.Path{PathElements: []ytbx.PathElement{named("nested"), named("data"), named("config.yaml")}}},
		{name: "missing mapping prefix", input: `{other: {}}`, path: ytbx.Path{PathElements: []ytbx.PathElement{named("missing"), named("data"), named("config.yaml")}}},
		{name: "nonmatching named list entry", input: `{items: [{name: x}]}`, path: ytbx.Path{PathElements: []ytbx.PathElement{named("items"), {Idx: -1, Key: "name", Name: "not-x"}, named("data"), named("config.yaml")}}},
		{name: "resource list with scalar entry before the resource", input: `{items: [42, {apiVersion: v1, kind: ConfigMap, metadata: {name: x}, data: {"config.yaml": "port: 8080"}}]}`, path: ytbx.Path{PathElements: []ytbx.PathElement{named("items"), resource, named("data"), named("config.yaml")}}, want: true},
		{name: "generic named list entry", input: `{items: [{name: x, apiVersion: v1, kind: ConfigMap, data: {"config.yaml": "port: 8080"}}]}`, path: ytbx.Path{PathElements: []ytbx.PathElement{named("items"), {Idx: -1, Key: "name", Name: "x"}, named("data"), named("config.yaml")}}, want: true},
		{name: "indexed list entry", input: `{items: [{apiVersion: v1, kind: ConfigMap, metadata: {name: x}, data: {"config.yaml": "port: 8080"}}]}`, path: ytbx.Path{PathElements: []ytbx.PathElement{named("items"), {Idx: 0}, named("data"), named("config.yaml")}}, want: true},
		{name: "invalid traversal element", input: `{items: {}}`, path: ytbx.Path{PathElements: []ytbx.PathElement{named("items"), {Idx: -1, Key: "name", Name: "x"}, named("data"), named("config.yaml")}}},
		{name: "unmatched resource list entry", input: `{items: [{apiVersion: v1, kind: ConfigMap, metadata: {name: y}, data: {"config.yaml": "port: 8080"}}]}`, path: ytbx.Path{PathElements: []ytbx.PathElement{named("items"), {Idx: -1, Key: "resource", Name: "v1/ConfigMap/x"}, named("data"), named("config.yaml")}}},
		{name: "resolved owner is not a mapping", input: `{items: [[{}]]}`, path: ytbx.Path{PathElements: []ytbx.PathElement{named("items"), {Idx: 0}, named("data"), named("config.yaml")}}},
		{name: "missing api version", input: `{kind: ConfigMap, data: {"config.yaml": "port: 8080"}}`, path: ytbx.Path{PathElements: []ytbx.PathElement{named("data"), named("config.yaml")}}},
		{name: "non-scalar kind", input: `{apiVersion: v1, kind: {}, data: {"config.yaml": "port: 8080"}}`, path: ytbx.Path{PathElements: []ytbx.PathElement{named("data"), named("config.yaml")}}},
		{name: "unsupported kind", input: `{apiVersion: v1, kind: Pod, data: {"config.yaml": "port: 8080"}}`, path: ytbx.Path{PathElements: []ytbx.PathElement{named("data"), named("config.yaml")}}},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			path := test.path
			if test.input != "" {
				documents, err := ytbx.LoadYAMLDocuments([]byte(test.input))
				if err != nil {
					t.Fatalf("loading fixture: %v", err)
				}
				path.Root = &ytbx.InputFile{Documents: documents}
			} else if test.name == "document root without one node" {
				path.Root = &ytbx.InputFile{Documents: []*yamlv3.Node{{Kind: yamlv3.DocumentNode}}}
			} else if test.name == "nil owner" {
				path.Root = &ytbx.InputFile{Documents: []*yamlv3.Node{nil}}
			}
			if path.Root != nil && path.DocumentIdx == 0 && len(path.Root.Documents) == 0 {
				t.Fatal("fixture has no YAML documents")
			}
			if got := isEmbeddedDocumentEntry(path); got != test.want {
				t.Errorf("isEmbeddedDocumentEntry() = %t, want %t", got, test.want)
			}
		})
	}
}

func TestParseEmbeddedDocumentsValidation(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  bool
	}{
		{name: "mapping", input: "a: 1", want: true},
		{name: "sequence", input: "- a\n- b", want: true},
		{name: "multiple documents", input: "a: 1\n---\nb: 2", want: true},
		{name: "trailing empty document", input: "a: 1\n---\n", want: true},
		{name: "leading empty document", input: "---\na: 1", want: true},
		{name: "empty only", input: "---\n---\n", want: false},
		{name: "null only", input: "null", want: false},
		{name: "scalar", input: "plain text", want: false},
		{name: "invalid YAML", input: "a: [", want: false},
		{name: "empty input", input: "", want: false},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			documents, ok := parseEmbeddedDocuments(test.input)
			if ok != test.want {
				t.Errorf("parseEmbeddedDocuments() ok = %t, want %t", ok, test.want)
			}
			if ok && len(documents) == 0 {
				t.Error("parseEmbeddedDocuments() returned no documents for valid input")
			}
		})
	}
}

func TestParseEmbeddedDocumentNodesDefensiveCases(t *testing.T) {
	cases := []struct {
		name      string
		documents []*yamlv3.Node
		want      bool
	}{
		{name: "nil document", documents: []*yamlv3.Node{nil}},
		{name: "empty document", documents: []*yamlv3.Node{{Kind: yamlv3.DocumentNode}}},
		{name: "nil root node", documents: []*yamlv3.Node{{Kind: yamlv3.DocumentNode, Content: []*yamlv3.Node{nil}}}},
		{name: "null followed by mapping", documents: []*yamlv3.Node{{Kind: yamlv3.DocumentNode, Content: []*yamlv3.Node{{Kind: yamlv3.ScalarNode, Tag: "!!null"}}}, {Kind: yamlv3.DocumentNode, Content: []*yamlv3.Node{{Kind: yamlv3.MappingNode}}}}, want: true},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			_, got := parseEmbeddedDocumentNodes(test.documents)
			if got != test.want {
				t.Errorf("parseEmbeddedDocumentNodes() = %t, want %t", got, test.want)
			}
		})
	}
}
