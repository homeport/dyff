// Copyright © 2019 The Homeport Team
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
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/gonvenience/bunt"
	"github.com/gonvenience/idem"
	"github.com/gonvenience/text"
	"github.com/gonvenience/ytbx"

	"github.com/mitchellh/hashstructure/v2"
	yamlv3 "go.yaml.in/yaml/v3"
)

// CompareOption sets a specific compare setting for the object comparison
type CompareOption func(*compareSettings)

// ListCompareStyle defines how lists without a usable identifier are compared
type ListCompareStyle string

const (
	// ListCompareStyleSafe only compares list entries with each other if it can
	// be assured that they belong together. For lists without identifiers,
	// this is only the case if both lists contain exactly one entry.
	ListCompareStyleSafe ListCompareStyle = "safe"

	// ListCompareStyleIndex compares entries by their position in lists without
	// identifiers, if both lists have the same length and all entries are maps
	// or lists. The order of the entries is assumed to be relevant, so a
	// reordered list is reported as modified entries.
	ListCompareStyleIndex ListCompareStyle = "index"
)

type compareSettings struct {
	ListCompareStyle                         ListCompareStyle
	NonStandardIdentifierGuessCountThreshold int
	IgnoreOrderChanges                       bool
	IgnoreWhitespaceChanges                  bool
	KubernetesEntityDetection                bool
	DetectRenames                            bool
	FormatStrings                            bool
	ParseEmbeddedDocuments                   bool
	ChompBlockScalars                        bool
	AdditionalIdentifiers                    []string
}

type compare struct {
	settings compareSettings
}

// AdditionalIdentifiers specifies additional identifiers that will be
// used as the key for matching maps from source to target.
func AdditionalIdentifiers(fieldNames ...string) CompareOption {
	return func(settings *compareSettings) {
		settings.AdditionalIdentifiers = append(settings.AdditionalIdentifiers, fieldNames...)
	}
}

// NonStandardIdentifierGuessCountThreshold specifies how many list entries are
// needed for the guess-the-identifier function to actually consider the key
// name. Or in short, if the lists only contain two entries each, there are more
// possibilities to find unique enough key, which might not qualify as such.
func NonStandardIdentifierGuessCountThreshold(nonStandardIdentifierGuessCountThreshold int) CompareOption {
	return func(settings *compareSettings) {
		settings.NonStandardIdentifierGuessCountThreshold = nonStandardIdentifierGuessCountThreshold
	}
}

// CompareListsBy sets the compare style for lists without a usable identifier
func CompareListsBy(style ListCompareStyle) CompareOption {
	return func(settings *compareSettings) {
		settings.ListCompareStyle = style
	}
}

// IgnoreOrderChanges disables the detection for changes of the order in lists
func IgnoreOrderChanges(value bool) CompareOption {
	return func(settings *compareSettings) {
		settings.IgnoreOrderChanges = value
	}
}

// IgnoreWhitespaceChanges disables the detection for whitespace only changes
func IgnoreWhitespaceChanges(value bool) CompareOption {
	return func(settings *compareSettings) {
		settings.IgnoreWhitespaceChanges = value
	}
}

// KubernetesEntityDetection enabled detecting entity identifiers from Kubernetes "kind:" and "metadata:" fields.
func KubernetesEntityDetection(value bool) CompareOption {
	return func(settings *compareSettings) {
		settings.KubernetesEntityDetection = value
	}
}

// DetectRenames enabled detection of renames so that it correlates two entries based on their identifier field
func DetectRenames(value bool) CompareOption {
	return func(settings *compareSettings) {
		settings.DetectRenames = value
	}
}

func FormatStrings(value bool) CompareOption {
	return func(settings *compareSettings) {
		settings.FormatStrings = value
	}
}

// ChompBlockScalars controls whether trailing newlines are ignored when comparing YAML block scalars.
func ChompBlockScalars(value bool) CompareOption {
	return func(settings *compareSettings) {
		settings.ChompBlockScalars = value
	}
}

// CompareInputFiles is one of the convenience main entry points for comparing
// objects. In this case the representation of an input file, which might
// contain multiple documents. It returns a report with the list of differences.
func CompareInputFiles(from ytbx.InputFile, to ytbx.InputFile, compareOptions ...CompareOption) (Report, error) {
	// initialize the comparator with the tool defaults
	cmpr := compare{
		settings: compareSettings{
			NonStandardIdentifierGuessCountThreshold: 3,
			IgnoreOrderChanges:                       false,
			KubernetesEntityDetection:                true,
		},
	}

	// apply the optional compare options provided to this function call
	for _, compareOption := range compareOptions {
		compareOption(&cmpr.settings)
	}

	// in case Kubernetes mode is enabled, try to compare documents in the YAML
	// file by their names rather than just by the order of the documents
	if cmpr.settings.KubernetesEntityDetection {
		var fromDocs, toDocs []*yamlv3.Node
		var fromNames, toNames []string

		for i := range from.Documents {
			if entry := from.Documents[i]; !isEmptyDocument(entry) {
				fromDocs = append(fromDocs, entry)
				if name, err := k8sItem.Name(entry.Content[0]); err == nil {
					fromNames = append(fromNames, name)
				}
			}
		}

		for i := range to.Documents {
			if entry := to.Documents[i]; !isEmptyDocument(entry) {
				toDocs = append(toDocs, entry)
				if name, err := k8sItem.Name(entry.Content[0]); err == nil {
					toNames = append(toNames, name)
				}
			}
		}

		// when the look-up of a name for each document in each file worked out, it
		// means that the documents are most likely Kubernetes resources, so a comparison
		// using the names can be done, otherwise, leave and continue with default behavior
		if len(fromNames) == len(fromDocs) && len(toNames) == len(toDocs) {
			// Reset the docs and names based on the collected details
			from.Documents, from.Names = fromDocs, fromNames
			to.Documents, to.Names = toDocs, toNames

			// Compare the document nodes
			result, err := cmpr.documentNodes(from, to)
			if err != nil {
				return Report{}, fmt.Errorf("comparing Kubernetes resources: %w", err)
			}
			return Report{from, to, result}, nil
		}
	}

	if len(from.Documents) != len(to.Documents) {
		return Report{}, fmt.Errorf("comparing YAMLs with a different number of documents is currently not supported")
	}

	var result []Diff
	for idx := range from.Documents {
		diffs, err := cmpr.objects(
			ytbx.Path{
				Root:        &from,
				DocumentIdx: idx,
			},
			from.Documents[idx],
			to.Documents[idx],
		)

		if err != nil {
			return Report{}, err
		}

		result = append(result, diffs...)
	}

	return Report{from, to, result}, nil
}

func (compare *compare) objects(path ytbx.Path, from *yamlv3.Node, to *yamlv3.Node) ([]Diff, error) {
	switch {
	case from == nil && to == nil:
		return []Diff{}, nil

	case (from == nil && to != nil) || (from != nil && to == nil):
		return []Diff{{
			&path,
			[]Detail{{
				Kind: MODIFICATION,
				From: from,
				To:   to,
			}},
		}}, nil

	case (from.Kind != to.Kind) || (from.Tag != to.Tag):
		return []Diff{{
			&path,
			[]Detail{{
				Kind: MODIFICATION,
				From: from,
				To:   to,
			}},
		}}, nil
	}

	return compare.nonNilSameKindNodes(path, from, to)
}

func (compare *compare) nonNilSameKindNodes(path ytbx.Path, from *yamlv3.Node, to *yamlv3.Node) ([]Diff, error) {
	var diffs []Diff
	var err error

	switch from.Kind {
	case yamlv3.DocumentNode:
		diffs, err = compare.objects(path, from.Content[0], to.Content[0])

	case yamlv3.MappingNode:
		diffs, err = compare.mappingNodes(path, from, to)

	case yamlv3.SequenceNode:
		diffs, err = compare.sequenceNodes(path, from, to)

	case yamlv3.ScalarNode:
		switch from.Tag {
		case "!!str":
			diffs, err = compare.nodeValues(path, from, to)

		case "!!null":
			// Ignore different ways to define a null value

		case "!!bool":
			diffs, err = compare.boolValues(path, from, to)

		default:
			if !equalScalarValues(from, to) {
				diffs, err = []Diff{{
					&path,
					[]Detail{{
						Kind: MODIFICATION,
						From: from,
						To:   to,
					}},
				}}, nil
			}
		}

	case yamlv3.AliasNode:
		diffs, err = compare.objects(path, from.Alias, to.Alias)

	default:
		err = fmt.Errorf("failed to compare objects due to unsupported kind %v", from.Kind)
	}

	return diffs, err
}

func equalScalarValues(from, to *yamlv3.Node) bool {
	if from.Value == to.Value {
		return true
	}

	switch from.Tag {
	case "!!int", "!!float":
		// Preserve the decoder's integer precision instead of converting to float64.
		var a, b any
		return from.Decode(&a) == nil && to.Decode(&b) == nil && a == b
	}

	return false
}

func (compare *compare) documentNodes(from, to ytbx.InputFile) ([]Diff, error) {
	var result []Diff

	type doc struct {
		node *yamlv3.Node
		idx  int
	}

	// A file can contain the same resource more than once, therefore documents
	// with the same name are told apart by the number of those before them
	type docKey struct {
		name  string
		count int
	}

	var createDocumentLookUpMap = func(inputFile ytbx.InputFile) (map[docKey]doc, []docKey, error) {
		var lookUpMap = make(map[docKey]doc)
		var counts = make(map[string]int)
		var keys []docKey

		for i, document := range inputFile.Documents {
			node := document.Content[0]

			name, err := k8sItem.Name(node)
			if err != nil {
				return nil, nil, err
			}

			key := docKey{name: name, count: counts[name]}
			counts[name]++

			keys = append(keys, key)
			lookUpMap[key] = doc{idx: i, node: node}
		}

		return lookUpMap, keys, nil
	}

	fromLookUpMap, fromKeys, err := createDocumentLookUpMap(from)
	if err != nil {
		return nil, err
	}

	toLookUpMap, toKeys, err := createDocumentLookUpMap(to)
	if err != nil {
		return nil, err
	}

	var removals []doc
	var additions []doc

	for _, key := range fromKeys {
		var fromItem = fromLookUpMap[key]
		if toItem, ok := toLookUpMap[key]; ok {
			// `from` and `to` contain the same `key` -> require comparison
			diffs, err := compare.objects(
				ytbx.Path{Root: &from, DocumentIdx: fromItem.idx},
				followAlias(fromItem.node),
				followAlias(toItem.node),
			)
			if err != nil {
				return nil, err
			}

			result = append(result, diffs...)
		} else {
			// `from` contain the `key`, but `to` does not -> removal
			removals = append(removals, fromItem)
		}
	}

	for _, key := range toKeys {
		var toItem = toLookUpMap[key]
		if _, ok := fromLookUpMap[key]; !ok {
			// `to` contains a `key` that `from` does not have -> addition
			additions = append(additions, toItem)
		}
	}

	candidateName := func(mappingNode *yamlv3.Node) string {
		name, _ := k8sItem.Name(mappingNode)
		return name
	}

	changes := idem.NewDocumentChanges(
		mapItemsToSlice(removals, func(d doc) *idem.RenameCandidate {
			return idem.NewRenameCandidate(
				candidateName(d.node),
				&ytbx.Path{Root: &from, DocumentIdx: d.idx},
				d.node,
			)
		}),
		mapItemsToSlice(additions, func(d doc) *idem.RenameCandidate {
			return idem.NewRenameCandidate(
				candidateName(d.node),
				&ytbx.Path{Root: &to, DocumentIdx: d.idx},
				d.node,
			)
		}),
	)

	if compare.settings.DetectRenames {
		if err := idem.DetectRenames(changes, nil); err != nil {
			return nil, err
		}
	}

	nameOf := func(key docKey) string { return key.name }
	fromNames, toNames := mapItemsToSlice(fromKeys, nameOf), mapItemsToSlice(toKeys, nameOf)

	// Push rename detection results
	for _, modified := range changes.ModifiedPairs() {
		diffs, err := compare.objects(
			*modified.To.Path,
			followAlias(modified.From.Doc),
			followAlias(modified.To.Doc),
		)
		if err != nil {
			return nil, err
		}
		result = append(result, diffs...)

		// Exclude from order change calculation
		fromNames, _ = reject(fromNames, modified.From.Name())
		toNames, _ = reject(toNames, modified.To.Name())
	}

	for _, removal := range changes.DeletedList {
		result = append(result, Diff{
			Path: removal.Path,
			Details: []Detail{{
				Kind: REMOVAL,
				From: &yamlv3.Node{
					Kind:    yamlv3.DocumentNode,
					Content: []*yamlv3.Node{removal.Doc},
				},
				To: nil,
			}},
		})
	}

	for _, addition := range changes.AddedList {
		result = append(result, Diff{
			Path: addition.Path,
			Details: []Detail{{
				Kind: ADDITION,
				From: nil,
				To: &yamlv3.Node{
					Kind:    yamlv3.DocumentNode,
					Content: []*yamlv3.Node{addition.Doc},
				},
			}},
		})
	}

	if !compare.settings.IgnoreOrderChanges && len(fromNames) == len(toNames) {
		for i := range fromNames {
			if fromNames[i] != toNames[i] {
				result = append(result, Diff{
					Details: []Detail{{
						Kind: ORDERCHANGE,
						From: AsSequenceNode(fromNames...),
						To:   AsSequenceNode(toNames...),
					}},
				})
				break
			}
		}
	}

	return result, nil
}

func (compare *compare) mappingNodes(path ytbx.Path, from *yamlv3.Node, to *yamlv3.Node) ([]Diff, error) {
	result := make([]Diff, 0)
	removals := []*yamlv3.Node{}
	additions := []*yamlv3.Node{}

	for i := 0; i < len(from.Content); i += 2 {
		key, fromItem := from.Content[i], from.Content[i+1]
		if toItem, ok := findValueByKey(to, key.Value); ok {
			// `from` and `to` contain the same `key` -> require comparison
			diffs, err := compare.objects(
				ytbx.NewPathWithNamedElement(path, key.Value),
				followAlias(fromItem),
				followAlias(toItem),
			)

			if err != nil {
				return nil, err
			}

			result = append(result, diffs...)

		} else {
			// `from` contain the `key`, but `to` does not -> removal
			removals = append(removals, key, fromItem)
		}
	}

	for i := 0; i < len(to.Content); i += 2 {
		key, toItem := to.Content[i], to.Content[i+1]
		if _, ok := findValueByKey(from, key.Value); !ok {
			// `to` contains a `key` that `from` does not have -> addition
			additions = append(additions, key, toItem)
		}
	}

	diff := Diff{Path: &path, Details: []Detail{}}

	if len(removals) > 0 {
		diff.Details = append(diff.Details,
			Detail{
				Kind: REMOVAL,
				From: &yamlv3.Node{
					Kind:    from.Kind,
					Tag:     from.Tag,
					Content: removals,
				},
				To: nil,
			},
		)
	}

	if len(additions) > 0 {
		diff.Details = append(diff.Details,
			Detail{
				Kind: ADDITION,
				From: nil,
				To: &yamlv3.Node{
					Kind:    to.Kind,
					Tag:     to.Tag,
					Content: additions,
				},
			},
		)
	}

	if len(diff.Details) > 0 {
		result = append([]Diff{diff}, result...)
	}

	return result, nil
}

func (compare *compare) sequenceNodes(path ytbx.Path, from *yamlv3.Node, to *yamlv3.Node) ([]Diff, error) {
	// Bail out quickly if there is nothing to check
	if len(from.Content) == 0 && len(to.Content) == 0 {
		return []Diff{}, nil
	}

	// check if a known identifier (e.g. name, or id) can be used
	if identifier, err := compare.getIdentifierFromNamedLists(from, to); err == nil {
		return compare.namedEntryLists(path, identifier, from, to)
	}

	// check if there is a field in all entries that could serve as an identifier
	if identifier := compare.getNonStandardIdentifierFromNamedLists(from, to); identifier != nil {
		return compare.namedEntryLists(path, identifier, from, to)
	}

	// check if Kubernetes resource fields can be used to identify items
	if identifier, err := compare.getIdentifierFromKubernetesEntityList(from, to); err == nil {
		return compare.namedEntryLists(path, identifier, from, to)
	}

	// in any other case, compare lists as simple lists by relying on hashes
	return compare.simpleLists(path, from, to)
}

func (compare *compare) simpleLists(path ytbx.Path, from *yamlv3.Node, to *yamlv3.Node) ([]Diff, error) {
	var removals, additions []*yamlv3.Node
	var fromLength, toLength = len(from.Content), len(to.Content)

	// Special case if both lists only contain one entry, then directly compare
	// the two entries with each other
	if fromLength == 1 && toLength == 1 {
		return compare.objects(
			ytbx.NewPathWithIndexedListElement(path, 0),
			followAlias(from.Content[0]),
			followAlias(to.Content[0]),
		)
	}

	if compare.settings.ListCompareStyle == ListCompareStyleIndex && indexComparable(from, to) {
		var result []Diff
		for idx := range from.Content {
			diffs, err := compare.objects(
				ytbx.NewPathWithIndexedListElement(path, idx),
				followAlias(from.Content[idx]),
				followAlias(to.Content[idx]),
			)
			if err != nil {
				return nil, err
			}

			result = append(result, diffs...)
		}

		return result, nil
	}

	var createLookUpMap = func(sequenceNode *yamlv3.Node) map[uint64][]int {
		var result = make(map[uint64][]int, len(sequenceNode.Content))
		for idx, entry := range sequenceNode.Content {
			var hash = compare.calcNodeHash(entry)
			if _, ok := result[hash]; !ok {
				result[hash] = []int{}
			}

			result[hash] = append(result[hash], idx)
		}

		return result
	}

	fromLookup := createLookUpMap(from)
	toLookup := createLookUpMap(to)

	// Fill two lists with the hashes of the entries of each list
	var fromCommon, toCommon []*yamlv3.Node

	for idxPos, fromValue := range from.Content {
		hash := compare.calcNodeHash(fromValue)
		_, ok := toLookup[hash]
		if ok {
			fromCommon = append(fromCommon, fromValue)
		}

		switch {
		case !ok:
			// `from` entry does not exist in `to` list
			removals = append(removals, from.Content[idxPos])

		case len(fromLookup[hash]) > len(toLookup[hash]):
			// `from` entry exists in `to` list, but there are duplicates and
			// the number of duplicates is smaller
			if !compare.hasEntry(removals, from.Content[idxPos]) {
				for i := 0; i < len(fromLookup[hash])-len(toLookup[hash]); i++ {
					removals = append(removals, from.Content[idxPos])
				}
			}
		}
	}

	for idxPos, toValue := range to.Content {
		hash := compare.calcNodeHash(toValue)
		_, ok := fromLookup[hash]
		if ok {
			toCommon = append(toCommon, toValue)
		}

		switch {
		case !ok:
			// `to` entry does not exist in `from` list
			additions = append(additions, to.Content[idxPos])

		case len(fromLookup[hash]) < len(toLookup[hash]):
			// `to` entry exists in `from` list, but there are duplicates and
			// the number of duplicates is increased
			if !compare.hasEntry(additions, to.Content[idxPos]) {
				for i := 0; i < len(toLookup[hash])-len(fromLookup[hash]); i++ {
					additions = append(additions, to.Content[idxPos])
				}
			}
		}
	}

	var orderChanges []Detail
	if !compare.settings.IgnoreOrderChanges {
		orderChanges = compare.findOrderChangesInSimpleList(fromCommon, toCommon)
	}

	return packChangesAndAddToResult([]Diff{}, path, orderChanges, additions, removals)
}

// indexComparable checks whether two lists can be compared by position: same
// length, and each pair of entries is either two maps or two lists.
func indexComparable(from *yamlv3.Node, to *yamlv3.Node) bool {
	if len(from.Content) != len(to.Content) || len(from.Content) < 2 {
		return false
	}

	for idx := range from.Content {
		fromKind, toKind := followAlias(from.Content[idx]).Kind, followAlias(to.Content[idx]).Kind
		if fromKind != toKind || (fromKind != yamlv3.MappingNode && fromKind != yamlv3.SequenceNode) {
			return false
		}
	}

	return true
}

func (compare *compare) namedEntryLists(path ytbx.Path, identifier listItemIdentifier, from *yamlv3.Node, to *yamlv3.Node) ([]Diff, error) {
	var removals, additions []*yamlv3.Node
	var result []Diff

	// Fill two lists with the names of the entries that are common in both lists
	fromLength := len(from.Content)
	fromNames := make([]string, 0, fromLength)
	toNames := make([]string, 0, fromLength)

	// Find entries that are common to both lists to compare them separately, and
	// find entries that are only in from, but not to and are therefore removed
	for _, fromEntry := range from.Content {
		name, err := identifier.Name(fromEntry)
		if err != nil {
			return nil, fmt.Errorf("failed to identify name: %w", err)
		}

		if toEntry, err := identifier.FindNodeByName(to, name); err == nil {
			// `from` and `to` have the same entry identified by identifier and name -> require comparison
			diffs, err := compare.objects(
				ytbx.NewPathWithNamedListElement(path, identifier, name),
				followAlias(fromEntry),
				followAlias(toEntry),
			)
			if err != nil {
				return nil, err
			}
			result = append(result, diffs...)
			fromNames = append(fromNames, name)

		} else {
			// `from` has an entry (identified by identifier and name), but `to` does not -> removal
			removals = append(removals, fromEntry)
		}
	}

	// Find entries that are only in to, but not from and are therefore added
	for _, toEntry := range to.Content {
		name, err := identifier.Name(toEntry)
		if err != nil {
			return nil, fmt.Errorf("failed to identify name: %w", err)
		}

		if _, err := identifier.FindNodeByName(from, name); err == nil {
			// `to` and `from` have the same entry identified by identifier and name (comparison already covered by previous range)
			toNames = append(toNames, name)

		} else {
			// `to` has an entry (identified by identifier and name), but `from` does not -> addition
			additions = append(additions, toEntry)
		}
	}

	var orderChanges []Detail
	if !compare.settings.IgnoreOrderChanges {
		orderChanges = findOrderChangesInNamedEntryLists(fromNames, toNames)
	}

	return packChangesAndAddToResult(result, path, orderChanges, additions, removals)
}

func (compare *compare) nodeValues(path ytbx.Path, from *yamlv3.Node, to *yamlv3.Node) ([]Diff, error) {
	if diffs, ok, err := compare.embeddedDocuments(path, from, to); ok {
		return diffs, err
	}

	if compare.settings.FormatStrings {
		var jsonFormat = func(input string) (string, bool) {
			var tmp any

			if err := json.Unmarshal([]byte(input), &tmp); err != nil {
				return "", false
			}

			var buf bytes.Buffer
			var encoder = json.NewEncoder(&buf)
			encoder.SetIndent("", "  ")
			if err := encoder.Encode(tmp); err != nil {
				return "", false
			}

			return buf.String(), true
		}

		if fromValue, ok := jsonFormat(from.Value); ok {
			if toValue, ok := jsonFormat(to.Value); ok {
				fromCopy := *from
				fromCopy.Value = fromValue
				from = &fromCopy

				toCopy := *to
				toCopy.Value = toValue
				to = &toCopy
			}
		}
	}

	fromValue, toValue := compare.formatScalar(from), compare.formatScalar(to)
	if strings.Compare(fromValue, toValue) != 0 {
		// leave and don't report any differences if ignore whitespaces changes is
		// configured and it is really only a whitespace only change between the strings
		if compare.settings.IgnoreWhitespaceChanges && isWhitespaceOnlyChange(fromValue, toValue) {
			return nil, nil
		}

		return []Diff{{&path, []Detail{{
			Kind: MODIFICATION,
			From: from,
			To:   to,
		}}}}, nil
	}

	return nil, nil
}

func (compare *compare) boolValues(path ytbx.Path, from *yamlv3.Node, to *yamlv3.Node) ([]Diff, error) {
	boolFrom, err := toBool(from.Value)
	if err != nil {
		return nil, err
	}
	boolTo, err := toBool(to.Value)
	if err != nil {
		return nil, err
	}
	result := make([]Diff, 0)
	if boolFrom != boolTo {
		result = append(result, Diff{
			&path,
			[]Detail{{
				Kind: MODIFICATION,
				From: from,
				To:   to,
			}},
		})
	}

	return result, nil
}

// this uses the various values mentioned in https://yaml.org/type/bool.html
var trueValues = [...]string{"y", "Y", "yes", "Yes", "YES", "true", "True", "TRUE", "on", "On", "ON"}
var falseValues = [...]string{"n", "N", "no", "No", "NO", "false", "False", "FALSE", "off", "Off", "OFF"}

func toBool(input string) (bool, error) {
	for _, t := range trueValues {
		if input == t {
			return true, nil
		}
	}
	for _, f := range falseValues {
		if input == f {
			return false, nil
		}
	}
	return false, fmt.Errorf("not a valid boolean value: '%s'", input)
}

func (compare *compare) findOrderChangesInSimpleList(fromCommon, toCommon []*yamlv3.Node) []Detail {
	// Try to find order changes ...
	if len(fromCommon) == len(toCommon) {
		for idx := range fromCommon {
			if compare.calcNodeHash(fromCommon[idx]) != compare.calcNodeHash(toCommon[idx]) {
				return []Detail{{
					Kind: ORDERCHANGE,
					From: &yamlv3.Node{Kind: yamlv3.SequenceNode, Content: fromCommon},
					To:   &yamlv3.Node{Kind: yamlv3.SequenceNode, Content: toCommon},
				}}
			}
		}
	}

	return []Detail{}
}

// hasEntry returns whether the given node is in the provided list. Not exactly
// a fast or efficient way to verify that a node is already in a list, but
// given that this should rarely be used it is ok for now.
func (compare *compare) hasEntry(list []*yamlv3.Node, searchEntry *yamlv3.Node) bool {
	var searchEntryHash = compare.calcNodeHash(searchEntry)
	for _, listEntry := range list {
		if searchEntryHash == compare.calcNodeHash(listEntry) {
			return true
		}
	}

	return false
}

// AsSequenceNode translates a string list into a SequenceNode
func AsSequenceNode(list ...string) *yamlv3.Node {
	result := make([]*yamlv3.Node, len(list))
	for i, entry := range list {
		result[i] = &yamlv3.Node{
			Kind:  yamlv3.ScalarNode,
			Tag:   "!!str",
			Value: entry,
		}
	}

	return &yamlv3.Node{
		Kind:    yamlv3.SequenceNode,
		Content: result,
	}
}

func findOrderChangesInNamedEntryLists(fromNames, toNames []string) []Detail {
	orderchanges := make([]Detail, 0)

	idxLookupMap := make(map[string]int, len(toNames))
	for idx, name := range toNames {
		idxLookupMap[name] = idx
	}

	// Try to find order changes ...
	for idx, name := range fromNames {
		if idxLookupMap[name] != idx {
			orderchanges = append(orderchanges, Detail{
				Kind: ORDERCHANGE,
				From: AsSequenceNode(fromNames...),
				To:   AsSequenceNode(toNames...),
			})
			break
		}
	}

	return orderchanges
}

func packChangesAndAddToResult(list []Diff, path ytbx.Path, orderchanges []Detail, additions, removals []*yamlv3.Node) ([]Diff, error) {
	// Prepare a diff for this path to added to the result set (if there are changes)
	diff := Diff{Path: &path, Details: []Detail{}}

	if len(orderchanges) > 0 {
		diff.Details = append(diff.Details, orderchanges...)
	}

	if len(removals) > 0 {
		diff.Details = append(diff.Details, Detail{
			Kind: REMOVAL,
			From: &yamlv3.Node{
				Kind:    yamlv3.SequenceNode,
				Tag:     "!!seq",
				Content: removals,
			},
			To: nil,
		})
	}

	if len(additions) > 0 {
		diff.Details = append(diff.Details, Detail{
			Kind: ADDITION,
			From: nil,
			To: &yamlv3.Node{
				Kind:    yamlv3.SequenceNode,
				Tag:     "!!seq",
				Content: additions,
			},
		})
	}

	// If there were changes added to the details list, we can safely add it to
	// the result set. Otherwise it the result set will be returned as-is.
	if len(diff.Details) > 0 {
		list = append([]Diff{diff}, list...)
	}

	return list, nil
}

func followAlias(node *yamlv3.Node) *yamlv3.Node {
	if node != nil && node.Alias != nil {
		return followAlias(node.Alias)
	}

	return node
}

func findValueByKey(mappingNode *yamlv3.Node, key string) (*yamlv3.Node, bool) {
	for i := 0; i < len(mappingNode.Content); i += 2 {
		k, v := followAlias(mappingNode.Content[i]), followAlias(mappingNode.Content[i+1])
		if k.Value == key {
			return v, true
		}
	}

	return nil, false
}

func (compare *compare) listItemIdentifierCandidates() []string {
	// Set default candidates that are most widly used
	var candidates = []string{"name", "key", "id"}

	// Add user supplied additional candidates (taking precedence over defaults)
	candidates = append(compare.settings.AdditionalIdentifiers, candidates...)

	// Add Kubernetes specific extra candidate
	if compare.settings.KubernetesEntityDetection {
		candidates = append(candidates, "manager")
	}

	return candidates
}

func (compare *compare) getIdentifierFromNamedLists(listA, listB *yamlv3.Node) (listItemIdentifier, error) {
	isCandidate := func(node *yamlv3.Node) bool {
		if node.Kind == yamlv3.ScalarNode {
			for _, entry := range compare.listItemIdentifierCandidates() {
				if node.Value == string(entry) {
					return true
				}
			}
		}

		return false
	}

	createKeyCountMap := func(sequenceNode *yamlv3.Node) map[string]map[string]struct{} {
		result := map[string]map[string]struct{}{}
		for _, entry := range sequenceNode.Content {
			switch entry.Kind {
			case yamlv3.MappingNode:
				for i := 0; i < len(entry.Content); i += 2 {
					k, v := followAlias(entry.Content[i]), followAlias(entry.Content[i+1])
					if isCandidate(k) {
						if _, found := result[k.Value]; !found {
							result[k.Value] = map[string]struct{}{}
						}

						result[k.Value][v.Value] = struct{}{}
					}
				}
			}
		}

		return result
	}

	counterA := createKeyCountMap(listA)
	counterB := createKeyCountMap(listB)

	// Check for the usual suspects: name, key, and id
	for _, identifier := range compare.listItemIdentifierCandidates() {
		if countA, okA := counterA[identifier]; okA && len(countA) == len(listA.Content) {
			if countB, okB := counterB[identifier]; okB && len(countB) == len(listB.Content) {
				return &singleField{identifier}, nil
			}
		}
	}

	return nil, fmt.Errorf("unable to find a key that can serve as an unique identifier")
}

func (compare *compare) getNonStandardIdentifierFromNamedLists(listA, listB *yamlv3.Node) listItemIdentifier {
	createKeyCountMap := func(list *yamlv3.Node) map[string]int {
		tmp := map[string]map[string]struct{}{}
		for _, entry := range list.Content {
			if entry.Kind != yamlv3.MappingNode {
				return map[string]int{}
			}

			for i := 0; i < len(entry.Content); i += 2 {
				k, v := followAlias(entry.Content[i]), followAlias(entry.Content[i+1])
				if k.Kind == yamlv3.ScalarNode && k.Tag == "!!str" &&
					v.Kind == yamlv3.ScalarNode && v.Tag == "!!str" {
					if _, ok := tmp[k.Value]; !ok {
						tmp[k.Value] = map[string]struct{}{}
					}

					tmp[k.Value][v.Value] = struct{}{}
				}
			}
		}

		result := map[string]int{}
		for key, value := range tmp {
			result[key] = len(value)
		}

		return result
	}

	listALength := len(listA.Content)
	listBLength := len(listB.Content)
	counterA := createKeyCountMap(listA)
	counterB := createKeyCountMap(listB)

	// Sort the keys to ensure deterministic order
	keysA := make([]string, 0, len(counterA))
	for keyA := range counterA {
		keysA = append(keysA, keyA)
	}
	sort.Strings(keysA)

	for _, keyA := range keysA {
		countA := counterA[keyA]
		if countB, ok := counterB[keyA]; ok {
			if countA == listALength && countB == listBLength && countA > compare.settings.NonStandardIdentifierGuessCountThreshold {
				return &singleField{keyA}
			}
		}
	}

	return nil
}

// getIdentifierFromKubernetesEntityList returns 'metadata.name' as a field identifier if the provided objects all have
// the key and no two objects in a list are the same resource.
func (compare *compare) getIdentifierFromKubernetesEntityList(listA, listB *yamlv3.Node) (listItemIdentifier, error) {
	if !compare.settings.KubernetesEntityDetection {
		return nil, fmt.Errorf("entity detection for Kubernetes resource is not enabled")
	}

	allHaveUniqueName := func(sequenceNode *yamlv3.Node) bool {
		names := map[string]struct{}{}
		for _, entry := range sequenceNode.Content {
			switch entry.Kind {
			case yamlv3.MappingNode:
				if name, err := k8sItem.Name(entry); err == nil {
					names[name] = struct{}{}
				}
			}
		}

		return len(names) == len(sequenceNode.Content)
	}

	if allHaveUniqueName(listA) && allHaveUniqueName(listB) {
		return k8sItem, nil
	}

	return nil, fmt.Errorf("unable to verify list entries to be Kubernetes resources using Kubernetes fields")
}

// isEmptyDocument returns true in case the given YAML node is an empty document
func isEmptyDocument(node *yamlv3.Node) bool {
	if node.Kind != yamlv3.DocumentNode {
		return false
	}

	switch len(node.Content) {
	case 1:
		// special case: content is just null (scalar)
		return node.Content[0].Kind == yamlv3.ScalarNode &&
			node.Content[0].Tag == "!!null"
	}

	return false
}

func (compare *compare) basicType(node *yamlv3.Node) interface{} {
	switch node.Kind {
	case yamlv3.DocumentNode:
		panic("document nodes are not supported to be translated into a basic type")

	case yamlv3.MappingNode:
		result := map[interface{}]interface{}{}
		for i := 0; i < len(node.Content); i += 2 {
			k, v := followAlias(node.Content[i]), followAlias(node.Content[i+1])

			// Keys are matched by their text only, same as in findValueByKey
			if k.Kind == yamlv3.ScalarNode {
				result[k.Value] = compare.basicType(v)
				continue
			}

			result[compare.basicType(k)] = compare.basicType(v)
		}

		return result

	case yamlv3.SequenceNode:
		result := []interface{}{}

		if compare.settings.IgnoreOrderChanges {
			sortNode(node)
		}

		for _, entry := range node.Content {
			result = append(result, compare.basicType(followAlias(entry)))
		}

		return result

	case yamlv3.ScalarNode:
		// Include the type so that, for example, 1 and "1" are different (a tag has no spaces)
		return node.Tag + " " + compare.formatScalar(node)

	case yamlv3.AliasNode:
		return compare.basicType(node.Alias)

	default:
		panic("should be unreachable")
	}
}

func (compare *compare) calcNodeHash(node *yamlv3.Node) (hash uint64) {
	var err error

	switch node.Kind {
	case yamlv3.MappingNode, yamlv3.SequenceNode:
		hash, err = hashstructure.Hash(compare.basicType(node), hashstructure.FormatV2, nil)

	case yamlv3.ScalarNode:
		hash, err = hashstructure.Hash(node.Tag+"/"+compare.formatScalar(node), hashstructure.FormatV2, nil)

	case yamlv3.AliasNode:
		hash = compare.calcNodeHash(followAlias(node))

	default:
		err = fmt.Errorf("kind %v is not supported", node.Kind)
	}

	if err != nil {
		panic(fmt.Errorf("failed to calculate hash of %#v: %w", node.Value, err))
	}

	return hash
}

func (compare *compare) formatScalar(node *yamlv3.Node) string {
	value := node.Value

	if isBlockScalarStyle(node.Style) {
		if compare.settings.ChompBlockScalars {
			value = strings.TrimRight(value, "\n")
		}
	}

	return value
}

func sortNode(node *yamlv3.Node) {
	sort.Slice(node.Content, func(i, j int) bool {
		a, b := node.Content[i], node.Content[j]

		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}

		if a.Tag != b.Tag {
			return strings.Compare(a.Tag, b.Tag) < 0
		}

		switch a.Kind {
		case yamlv3.ScalarNode:
			return strings.Compare(a.Value, b.Value) < 0
		}

		return len(a.Content) < len(b.Content)
	})
}

func isList(node *yamlv3.Node) bool {
	switch node.Kind {
	case yamlv3.SequenceNode:
		return true
	}

	return false
}

// ChangeRoot changes the root of an input file to a position inside its
// document based on the given path. Input files with more than one document are
// not supported, since they could have multiple elements with that path.
func ChangeRoot(inputFile *ytbx.InputFile, path string, useGoPatchPaths bool, translateListToDocuments bool) error {
	multipleDocuments := len(inputFile.Documents) != 1

	if multipleDocuments {
		return fmt.Errorf("change root for an input file is only possible if there is only one document, but %s contains %s",
			inputFile.Location,
			text.Plural(len(inputFile.Documents), "document"))
	}

	// For reference reasons, keep the original root level
	originalRoot := inputFile.Documents[0]

	// Find the object at the given path
	obj, err := ytbx.Grab(inputFile.Documents[0], path)
	if err != nil {
		return err
	}

	wrapInDocumentNodes := func(list []*yamlv3.Node) []*yamlv3.Node {
		result := make([]*yamlv3.Node, len(list))
		for i := range list {
			result[i] = &yamlv3.Node{
				Kind:    yamlv3.DocumentNode,
				Content: []*yamlv3.Node{list[i]},
			}
		}

		return result
	}

	if translateListToDocuments && isList(obj) {
		// Change root of input file main document to a new list of documents based on the the list that was found
		inputFile.Documents = wrapInDocumentNodes(obj.Content)

	} else {
		// Change root of input file main document to the object that was found
		inputFile.Documents = wrapInDocumentNodes([]*yamlv3.Node{obj})
	}

	// Parse path string and create nicely formatted output path
	if resolvedPath, err := ytbx.ParsePathString(path, originalRoot); err == nil {
		path = pathToString(&resolvedPath, useGoPatchPaths, multipleDocuments)
	}

	inputFile.Note = fmt.Sprintf("YAML root was changed to %s", path)

	return nil
}

func pathToString(path *ytbx.Path, useGoPatchPaths bool, showPathRoot bool) string {
	var result string

	if useGoPatchPaths {
		result = styledGoPatchPath(path)

	} else {
		result = styledDotStylePath(path)
	}

	if path != nil && showPathRoot {
		result += bunt.Sprintf("  LightSteelBlue{(%s)}", path.RootDescription())
	}

	return result
}

func grab(node *yamlv3.Node, pathString string) (*yamlv3.Node, error) {
	return ytbx.Grab(
		&yamlv3.Node{
			Kind:    yamlv3.DocumentNode,
			Content: []*yamlv3.Node{node},
		},
		pathString,
	)
}

func isWhitespaceOnlyChange(from string, to string) bool {
	return strings.Trim(from, " \n") == strings.Trim(to, " \n")
}

// isBlockScalarStyle reports whether style includes a literal or folded block style.
// YAML styles are bit flags, so explicitly tagged scalars can include TaggedStyle too.
func isBlockScalarStyle(style yamlv3.Style) bool {
	return style&yamlv3.LiteralStyle != 0 || style&yamlv3.FoldedStyle != 0
}
