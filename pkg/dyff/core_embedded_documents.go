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
	"encoding/base64"
	"path/filepath"
	"strings"

	"github.com/gonvenience/ytbx"
	yamlv3 "go.yaml.in/yaml/v3"
)

// ParseEmbeddedDocuments enables parsing YAML and JSON documents embedded in
// Kubernetes ConfigMaps and Secrets (including base64-encoded Secret.data),
// recognized by the filename extension of their key, as structured data.
func ParseEmbeddedDocuments(value bool) CompareOption {
	return func(settings *compareSettings) {
		settings.ParseEmbeddedDocuments = value
	}
}

// embeddedDocuments compares two string values as structured documents when
// they are embedded in a Kubernetes ConfigMap or Secret. If either value cannot
// be decoded as one or more mapping/list documents, it is compared as text.
func (compare *compare) embeddedDocuments(path ytbx.Path, from *yamlv3.Node, to *yamlv3.Node) ([]Diff, bool, error) {
	if !compare.settings.ParseEmbeddedDocuments || !isEmbeddedDocumentEntry(path) {
		return nil, false, nil
	}

	kind, field, _ := embeddedDocumentEntry(path)

	fromValue, toValue := from.Value, to.Value
	if kind == "Secret" && field == "data" {
		fromDecoded, fromErr := base64.StdEncoding.DecodeString(fromValue)
		toDecoded, toErr := base64.StdEncoding.DecodeString(toValue)
		if fromErr != nil || toErr != nil {
			return nil, false, nil
		}
		fromValue, toValue = string(fromDecoded), string(toDecoded)
	}

	fromDocuments, fromOK := parseEmbeddedDocuments(fromValue)
	toDocuments, toOK := parseEmbeddedDocuments(toValue)
	if !fromOK || !toOK {
		return nil, false, nil
	}

	// If either side contains multiple documents, compare both sides as document lists.
	var fromNode, toNode *yamlv3.Node
	if len(fromDocuments) == 1 && len(toDocuments) == 1 {
		fromNode, toNode = fromDocuments[0], toDocuments[0]
	} else {
		fromNode, toNode = documentList(fromDocuments), documentList(toDocuments)
	}

	diffs, err := compare.objects(path, fromNode, toNode)
	return diffs, true, err
}

func documentList(documents []*yamlv3.Node) *yamlv3.Node {
	return &yamlv3.Node{Kind: yamlv3.SequenceNode, Tag: "!!seq", Content: documents}
}

func isEmbeddedDocumentEntry(path ytbx.Path) bool {
	_, _, ok := embeddedDocumentEntry(path)
	return ok
}

// embeddedDocumentEntry resolves the ConfigMap or Secret that owns an embedded
// document entry, including resources nested in List.items.
func embeddedDocumentEntry(path ytbx.Path) (kind, field string, ok bool) {
	if path.Root == nil || path.DocumentIdx < 0 || path.DocumentIdx >= len(path.Root.Documents) || len(path.PathElements) < 2 {
		return "", "", false
	}
	if path.PathElements[0].Idx != -1 || path.PathElements[0].Name == "" {
		return "", "", false
	}

	dataElement := path.PathElements[len(path.PathElements)-2]
	keyElement := path.PathElements[len(path.PathElements)-1]
	if dataElement.Idx != -1 || dataElement.Key != "" || dataElement.Name == "" || keyElement.Idx != -1 || keyElement.Key != "" || keyElement.Name == "" {
		return "", "", false
	}

	field = dataElement.Name
	if field != "data" && field != "stringData" {
		return "", "", false
	}
	if ext := strings.ToLower(filepath.Ext(keyElement.Name)); ext != ".yaml" && ext != ".yml" && ext != ".json" {
		return "", "", false
	}

	owner := followAlias(path.Root.Documents[path.DocumentIdx])
	if owner != nil && owner.Kind == yamlv3.DocumentNode {
		if len(owner.Content) != 1 {
			return "", "", false
		}
		owner = followAlias(owner.Content[0])
	}

	for _, element := range path.PathElements[:len(path.PathElements)-2] {
		if owner == nil {
			return "", "", false
		}
		owner = followAlias(owner)
		switch {
		case element.Name != "" && element.Key == "" && owner.Kind == yamlv3.MappingNode:
			var found bool
			owner, found = findValueByKey(owner, element.Name)
			if !found {
				return "", "", false
			}
		case element.Name != "" && element.Key != "" && owner.Kind == yamlv3.SequenceNode:
			var match *yamlv3.Node
			for _, item := range owner.Content {
				item = followAlias(item)
				if item == nil || item.Kind != yamlv3.MappingNode {
					continue
				}
				if element.Key == "resource" {
					name, err := k8sItem.Name(item)
					if err == nil && name == element.Name {
						match = item
						break
					}
					continue
				}
				value, found := findValueByKey(item, element.Key)
				if found && value.Value == element.Name {
					match = item
					break
				}
			}
			if match == nil {
				return "", "", false
			}
			owner = match
		case element.Idx >= 0 && owner.Kind == yamlv3.SequenceNode && element.Idx < len(owner.Content):
			owner = owner.Content[element.Idx]
		default:
			return "", "", false
		}
	}

	owner = followAlias(owner)
	if owner == nil || owner.Kind != yamlv3.MappingNode {
		return "", "", false
	}
	apiVersion, found := findValueByKey(owner, "apiVersion")
	if !found || apiVersion.Value != "v1" {
		return "", "", false
	}
	kindNode, found := findValueByKey(owner, "kind")
	if !found || kindNode.Kind != yamlv3.ScalarNode {
		return "", "", false
	}

	kind = kindNode.Value
	switch {
	case kind == "ConfigMap" && field == "data":
		return kind, field, true
	case kind == "Secret" && (field == "data" || field == "stringData"):
		return kind, field, true
	default:
		return "", "", false
	}
}

// parseEmbeddedDocuments parses YAML/JSON and accepts only mappings and lists.
// Empty/null documents are skipped; an input containing only null documents is
// not considered structured embedded data.
func parseEmbeddedDocuments(content string) ([]*yamlv3.Node, bool) {
	documents, err := ytbx.LoadYAMLDocuments([]byte(content))
	if err != nil {
		return nil, false
	}

	return parseEmbeddedDocumentNodes(documents)
}

func parseEmbeddedDocumentNodes(documents []*yamlv3.Node) ([]*yamlv3.Node, bool) {
	var parsed []*yamlv3.Node
	for _, document := range documents {
		if document == nil || len(document.Content) == 0 {
			continue
		}
		node := followAlias(document.Content[0])
		if node == nil {
			return nil, false
		}
		if node.Kind == yamlv3.ScalarNode && node.Tag == "!!null" {
			continue
		}
		switch node.Kind {
		case yamlv3.MappingNode, yamlv3.SequenceNode:
			parsed = append(parsed, node)
		default:
			return nil, false
		}
	}

	return parsed, len(parsed) > 0
}
