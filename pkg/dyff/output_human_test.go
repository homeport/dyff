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

package dyff_test

import (
	"bufio"
	"bytes"
	"fmt"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	. "github.com/gonvenience/bunt"

	"github.com/gonvenience/ytbx"
	yamlv3 "go.yaml.in/yaml/v3"

	"github.com/homeport/dyff/pkg/dyff"
)

var _ = Describe("countTextLines", func() {
	var value string
	var count int

	JustBeforeEach(func() {
		count = dyff.CountTextLines(value)
	})

	Context("with empty text", func() {
		BeforeEach(func() {
			value = ""
		})

		It("returns zero lines", func() {
			Expect(count).To(Equal(0))
		})
	})

	Context("with one unterminated line", func() {
		BeforeEach(func() {
			value = "unchanged"
		})

		It("counts one line", func() {
			Expect(count).To(Equal(1))
		})
	})

	Context("with multiple unterminated lines", func() {
		BeforeEach(func() {
			value = "one\ntwo"
		})

		It("counts both lines", func() {
			Expect(count).To(Equal(2))
		})
	})

	Context("with multiple newline-terminated lines", func() {
		BeforeEach(func() {
			value = "one\ntwo\n"
		})

		It("does not count the trailing newline as a line", func() {
			Expect(count).To(Equal(2))
		})
	})

	Context("with a single blank line", func() {
		BeforeEach(func() {
			value = "\n"
		})

		It("counts one line", func() {
			Expect(count).To(Equal(1))
		})
	})
})

var _ = Describe("human readable report", func() {
	Context("reporting differences", func() {
		BeforeEach(func() {
			SetColorSettings(OFF, OFF)
		})

		AfterEach(func() {
			SetColorSettings(AUTO, AUTO)
		})

		It("should show a nice string difference", func() {
			content := singleDiff("/some/yaml/structure/string", dyff.MODIFICATION, "fOObar?", "Foobar!")
			Expect(humanDiff(content)).To(BeEquivalentTo(`
some.yaml.structure.string
  ± value change
    - fOObar?
    + Foobar!

`))
		})

		It("should show a nice integer difference", func() {
			content := singleDiff("/some/yaml/structure/int", dyff.MODIFICATION, 12, 147)
			Expect(humanDiff(content)).To(BeEquivalentTo(`
some.yaml.structure.int
  ± value change
    - 12
    + 147

`))
		})

		It("should show a type difference", func() {
			content := singleDiff("/some/yaml/structure/test", dyff.MODIFICATION, 12, 12.0)
			Expect(humanDiff(content)).To(BeEquivalentTo(`
some.yaml.structure.test
  ± type change from int to float
    - 12
    + 12

`))
		})

		It("should not shorten custom tags in a type difference", func() {
			result, err := compare(yml("key: !Ref foo"), yml("key: !Sub foo"))
			Expect(err).To(BeNil())
			Expect(result).To(HaveLen(1))
			Expect(humanDiff(result[0])).To(BeEquivalentTo(`
key
  ± type change from !Ref to !Sub
    - foo
    + foo

`))
		})

		It("should not panic if a custom tag has only one character", func() {
			result, err := compare(yml("key: !<x> foo"), yml("key: foo"))
			Expect(err).To(BeNil())
			Expect(result).To(HaveLen(1))
			Expect(humanDiff(result[0])).To(BeEquivalentTo(`
key
  ± type change from x to string
    - foo
    + foo

`))
		})

		It("should return that strings are identical if only the usage of whitespaces differs", func() {
			from := yml(`---
input: |+
  This is a text with
  newlines and stuff
  to show case whitespace
  issues.
`)

			to := yml(`---
input: |+
  This is a text with
  newlines and stuff
  to show case whitespace
  issues.

`)

			result, err := compare(from, to)
			Expect(err).To(BeNil())
			Expect(result).NotTo(BeNil())
			Expect(len(result)).To(BeEquivalentTo(1))
			Expect(result[0]).To(BeSameDiffAs(singleDiff("/input",
				dyff.MODIFICATION,
				"This is a text with"+"\n"+"newlines and stuff"+"\n"+"to show case whitespace"+"\n"+"issues.\n",
				"This is a text with"+"\n"+"newlines and stuff"+"\n"+"to show case whitespace"+"\n"+"issues.\n\n")))

			Expect(humanDiff(result[0])).To(BeEquivalentTo("\ninput\n  ± whitespace only change\n    - This·is·a·text·with↵         + This·is·a·text·with↵\n" +
				"      newlines·and·stuff↵            newlines·and·stuff↵\n" +
				"      to·show·case·whitespace↵       to·show·case·whitespace↵\n" +
				"      issues.↵                       issues.↵\n" +
				"                                     ↵\n\n\n"))
		})

		It("should show a binary data difference in hex dump style", func() {
			compareAgainstExpectedHuman("../../assets/binary/from.yml",
				"../../assets/binary/to.yml",
				"../../assets/binary/dyff.expected",
				false,
			)
		})

		It("should indent every line of multi-line comments", func() {
			compareAgainstExpectedHuman("../../assets/comments/from.yml",
				"../../assets/comments/to.yml",
				"../../assets/comments/expected.human",
				false,
			)
		})

		It("should show the testbed results as expected", func() {
			compareAgainstExpectedHuman("../../assets/testbed/from.yml",
				"../../assets/testbed/to.yml",
				"../../assets/testbed/expected-dyff-spruce.human",
				false,
			)

			compareAgainstExpectedHuman("../../assets/testbed/from.yml",
				"../../assets/testbed/to.yml",
				"../../assets/testbed/expected-dyff-gopatch.human",
				true,
			)
		})

		It("should report each file level change separately for better readability", func() {
			compareAgainstExpectedHuman(
				assets("kubernetes/multi-docs-file-level/from.yaml"),
				assets("kubernetes/multi-docs-file-level/to.yaml"),
				assets("kubernetes/multi-docs-file-level/expected-dyff.human"),
				false,
			)
		})

		It("should detect renames for kubernetes documents", func() {
			compareAgainstExpectedHuman(
				assets("kubernetes/rename/from.yaml"),
				assets("kubernetes/rename/to.yaml"),
				assets("kubernetes/rename/expected-dyff.human"),
				false,
				dyff.DetectRenames(true),
			)
		})
	})

	Context("nicely colored human readable differences", func() {
		BeforeEach(func() {
			SetColorSettings(ON, ON)
		})

		AfterEach(func() {
			SetColorSettings(AUTO, AUTO)
		})

		It("should show nicely colored difference output", func() {
			compareAgainstExpectedHuman(
				"../../assets/colors/from.yml",
				"../../assets/colors/to.yml",
				"../../assets/colors/dyff.expected",
				false,
			)
		})
	})

	Context("human path rendering", func() {
		BeforeEach(func() {
			SetColorSettings(ON, ON)
		})

		AfterEach(func() {
			SetColorSettings(AUTO, AUTO)
		})

		It("should render path with underscores correctly (https://github.com/homeport/dyff/issues/33)", func() {
			// Please note: The actual error is in the gonvenience package, this test
			// case exists to verify the issue from with dyff.

			path, err := ytbx.ParseGoPatchStylePathString("/variables/name=ROUTER_TLS_PEM/options")
			Expect(err).ToNot(HaveOccurred())

			content := singleDiff(path.String(), dyff.MODIFICATION, 12, 12.0)
			actual := humanDiff(content)

			Expect(fmt.Sprintf("%#v", RemoveAllEscapeSequences(actual))).To(
				BeEquivalentTo(fmt.Sprintf("%#v", `
variables.ROUTER_TLS_PEM.options
  ± type change from int to float
    - 12
    + 12

`)))
		})
	})

	Context("human friendly multiline text differences", func() {
		BeforeEach(func() {
			SetColorSettings(ON, ON)
		})

		AfterEach(func() {
			SetColorSettings(AUTO, AUTO)
		})

		It("should use human friendly compact diff of multiline text differences", func() {
			compareAgainstExpectedHuman(
				assets("kubernetes/configmaps/from.yml"),
				assets("kubernetes/configmaps/to.yml"),
				assets("kubernetes/configmaps/expected-dyff-spruce.human"),
				false,
			)
		})

		It("should use human friendly compact diff of multiline text differences for complex files", func() {
			compareAgainstExpectedHuman(
				assets("multiline/from.yml"),
				assets("multiline/to.yml"),
				assets("multiline/expected-dyff-spruce.human"),
				false,
			)
		})

		It("should mark skipped multiline text between changes when context is 0", func() {
			from, to := loadFiles(
				assets("issues", "issue-439", "from.yml"),
				assets("issues", "issue-439", "to.yml"),
			)

			report, err := dyff.CompareInputFiles(from, to)
			Expect(err).ToNot(HaveOccurred())

			reportWriter := &dyff.HumanReport{
				Report:                report,
				Indent:                2,
				OmitHeader:            true,
				MinorChangeThreshold:  0.1,
				MultilineContextLines: 0,
			}

			buffer := &bytes.Buffer{}
			writer := bufio.NewWriter(buffer)
			Expect(reportWriter.WriteReport(writer)).To(Succeed())
			Expect(writer.Flush()).To(Succeed())

			actual := RemoveAllEscapeSequences(buffer.String())
			Expect(actual).To(ContainSubstring("(two inserts, no deletions)"))
			Expect(actual).To(ContainSubstring("    + new-1\n      [five lines unchanged]\n    + new-2\n"))
		})

		It("should mark skipped multiline text before a deletion when context is 0", func() {
			from, to := loadFiles(
				assets("issues", "issue-439", "to.yml"),
				assets("issues", "issue-439", "from.yml"),
			)

			report, err := dyff.CompareInputFiles(from, to)
			Expect(err).ToNot(HaveOccurred())

			reportWriter := &dyff.HumanReport{
				Report:                report,
				Indent:                2,
				OmitHeader:            true,
				MinorChangeThreshold:  0.1,
				MultilineContextLines: 0,
			}

			buffer := &bytes.Buffer{}
			writer := bufio.NewWriter(buffer)
			Expect(reportWriter.WriteReport(writer)).To(Succeed())
			Expect(writer.Flush()).To(Succeed())

			actual := RemoveAllEscapeSequences(buffer.String())
			Expect(actual).To(ContainSubstring("(no inserts, two deletions)"))
			Expect(actual).To(ContainSubstring("    - new-1\n      [five lines unchanged]\n    - new-2\n"))
		})

		It("should only keep multiline context adjacent to changes (https://github.com/homeport/dyff/issues/686)", func() {
			from, to := loadFiles(
				assets("issues", "issue-686", "from.yml"),
				assets("issues", "issue-686", "to.yml"),
			)

			report, err := dyff.CompareInputFiles(from, to)
			Expect(err).ToNot(HaveOccurred())

			reportWriter := &dyff.HumanReport{
				Report:                report,
				Indent:                2,
				UseIndentLines:        true,
				OmitHeader:            true,
				MinorChangeThreshold:  0.1,
				MultilineContextLines: 2,
			}

			buffer := &bytes.Buffer{}
			writer := bufio.NewWriter(buffer)
			Expect(reportWriter.WriteReport(writer)).To(Succeed())
			Expect(writer.Flush()).To(Succeed())

			actual := RemoveAllEscapeSequences(buffer.String())
			Expect(actual).To(ContainSubstring("minReplicas: 2"))
			Expect(actual).To(ContainSubstring("minReplicas: 3"))
			Expect(actual).To(ContainSubstring("autoscaling:"))
			Expect(actual).To(ContainSubstring("maxReplicas: 10"))
			// Leading/trailing file bookends must not appear when context is local only.
			Expect(actual).ToNot(ContainSubstring("registry: custom-registry"))
			Expect(actual).ToNot(ContainSubstring("priorityClassName"))
			Expect(actual).ToNot(ContainSubstring("unchanged)"))
		})
	})

	Context("reported output issues (without colors)", func() {
		BeforeEach(func() {
			SetColorSettings(OFF, OFF)
		})

		AfterEach(func() {
			SetColorSettings(AUTO, AUTO)
		})

		It("should use correct indentions for all kind of changes", func() {
			compareAgainstExpectedHuman("../../assets/issues/issue-89/from.yml",
				"../../assets/issues/issue-89/to.yml",
				"../../assets/issues/issue-89/expected-dyff-spruce.human",
				false,
			)
		})
	})

	Context("reported output issues (with colors)", func() {
		BeforeEach(func() {
			SetColorSettings(ON, ON)
		})

		AfterEach(func() {
			SetColorSettings(AUTO, AUTO)
		})

		It("should not parse markdown in multiline text diff output", func() {
			compareAgainstExpectedHuman(
				assets("issues", "issue-225", "from.yml"),
				assets("issues", "issue-225", "to.yml"),
				assets("issues", "issue-225", "expected-dyff-spruce.human"),
				false,
			)
		})
	})

	Context("line number output", func() {
		BeforeEach(func() {
			SetColorSettings(OFF, OFF)
		})

		AfterEach(func() {
			SetColorSettings(AUTO, AUTO)
		})

		It("should show both from and to line numbers for modifications", func() {
			from := &yamlv3.Node{Kind: yamlv3.ScalarNode, Tag: "!!str", Value: "old-value", Line: 5}
			to := &yamlv3.Node{Kind: yamlv3.ScalarNode, Tag: "!!str", Value: "new-value", Line: 8}

			diff := dyff.Diff{
				Path: path("/some/key"),
				Details: []dyff.Detail{{
					Kind: dyff.MODIFICATION,
					From: from,
					To:   to,
				}},
			}

			output := humanDiffWithLineNumbers(diff)
			Expect(output).To(ContainSubstring("(line 5 -> 8)"))
			Expect(output).To(ContainSubstring("± value change"))
		})

		It("should show a single line number when a modification stays on the same line", func() {
			from := &yamlv3.Node{Kind: yamlv3.ScalarNode, Tag: "!!str", Value: "old-value", Line: 5}
			to := &yamlv3.Node{Kind: yamlv3.ScalarNode, Tag: "!!str", Value: "new-value", Line: 5}

			diff := dyff.Diff{
				Path: path("/some/key"),
				Details: []dyff.Detail{{
					Kind: dyff.MODIFICATION,
					From: from,
					To:   to,
				}},
			}

			output := humanDiffWithLineNumbers(diff)
			Expect(output).To(ContainSubstring("(line 5)"))
			Expect(output).NotTo(ContainSubstring("(line 5 -> 5)"))
		})

		It("should show only to-line number for additions", func() {
			to := &yamlv3.Node{
				Kind: yamlv3.SequenceNode,
				Tag:  "!!seq",
				Line: 10,
				Content: []*yamlv3.Node{
					{Kind: yamlv3.ScalarNode, Tag: "!!str", Value: "new-entry"},
				},
			}

			diff := dyff.Diff{
				Path: path("/some/list"),
				Details: []dyff.Detail{{
					Kind: dyff.ADDITION,
					From: nil,
					To:   to,
				}},
			}

			output := humanDiffWithLineNumbers(diff)
			Expect(output).To(ContainSubstring("(line 10)"))
			Expect(output).NotTo(ContainSubstring("->"))
		})

		It("should show only from-line number for removals", func() {
			from := &yamlv3.Node{
				Kind: yamlv3.SequenceNode,
				Tag:  "!!seq",
				Line: 15,
				Content: []*yamlv3.Node{
					{Kind: yamlv3.ScalarNode, Tag: "!!str", Value: "old-entry"},
				},
			}

			diff := dyff.Diff{
				Path: path("/some/list"),
				Details: []dyff.Detail{{
					Kind: dyff.REMOVAL,
					From: from,
					To:   nil,
				}},
			}

			output := humanDiffWithLineNumbers(diff)
			Expect(output).To(ContainSubstring("(line 15)"))
			Expect(output).NotTo(ContainSubstring("->"))
		})

		It("should find lines in grouped additions and removals", func() {
			from := &yamlv3.Node{
				Kind: yamlv3.MappingNode,
				Content: []*yamlv3.Node{
					{Kind: yamlv3.ScalarNode, Value: "old-key", Line: 11},
					{Kind: yamlv3.ScalarNode, Value: "old-value", Line: 11},
				},
			}
			to := &yamlv3.Node{
				Kind: yamlv3.MappingNode,
				Content: []*yamlv3.Node{
					{Kind: yamlv3.ScalarNode, Value: "new-key", Line: 21},
					{Kind: yamlv3.ScalarNode, Value: "new-value", Line: 21},
				},
			}

			diff := dyff.Diff{
				Path: path("/some/map"),
				Details: []dyff.Detail{
					{Kind: dyff.REMOVAL, From: from},
					{Kind: dyff.ADDITION, To: to},
				},
			}

			output := humanDiffWithLineNumbers(diff)
			Expect(output).To(ContainSubstring("(line 11 -> 21)"))
		})

		It("should show line numbers in diff-syntax output", func() {
			from := &yamlv3.Node{Kind: yamlv3.ScalarNode, Tag: "!!str", Value: "old", Line: 5}
			to := &yamlv3.Node{Kind: yamlv3.ScalarNode, Tag: "!!str", Value: "new", Line: 8}
			reporter := dyff.DiffSyntaxReport{
				PathPrefix:            "@@",
				RootDescriptionPrefix: "#",
				ChangeTypePrefix:      "!",
				HumanReport: dyff.HumanReport{
					Report: dyff.Report{Diffs: []dyff.Diff{{
						Path: path("/some/key"),
						Details: []dyff.Detail{{
							Kind: dyff.MODIFICATION,
							From: from,
							To:   to,
						}},
					}}},
					IncludeLineNumbers: true,
					OmitHeader:         true,
				},
			}

			var buf bytes.Buffer
			Expect(reporter.WriteReport(&buf)).To(BeNil())
			Expect(buf.String()).To(ContainSubstring("some.key  (line 5 -> 8) @@"))
		})

		It("should not show line numbers when nodes have no line info", func() {
			diff := singleDiff("/some/key", dyff.MODIFICATION, "old", "new")

			output := humanDiffWithLineNumbers(diff)
			Expect(output).NotTo(ContainSubstring("(line"))
		})

		It("should not show line numbers when IncludeLineNumbers is disabled", func() {
			from := &yamlv3.Node{Kind: yamlv3.ScalarNode, Tag: "!!str", Value: "old", Line: 5}
			to := &yamlv3.Node{Kind: yamlv3.ScalarNode, Tag: "!!str", Value: "new", Line: 8}

			diff := dyff.Diff{
				Path: path("/some/key"),
				Details: []dyff.Detail{{
					Kind: dyff.MODIFICATION,
					From: from,
					To:   to,
				}},
			}

			// humanDiff does NOT set IncludeLineNumbers
			output := humanDiff(diff)
			Expect(output).NotTo(ContainSubstring("(line"))
		})

		It("should show line numbers from real parsed YAML files", func() {
			from, to := loadFiles("../../assets/testbed/from.yml", "../../assets/testbed/to.yml")

			report, err := dyff.CompareInputFiles(from, to)
			Expect(err).To(BeNil())
			Expect(len(report.Diffs)).To(BeNumerically(">", 0))

			reporter := &dyff.HumanReport{
				Report:             report,
				Indent:             2,
				OmitHeader:         true,
				IncludeLineNumbers: true,
			}

			var buf bytes.Buffer
			Expect(reporter.WriteReport(&buf)).To(BeNil())

			output := buf.String()
			// The testbed files are real parsed YAML, so go-yaml should
			// populate Line fields and we should see at least one "(line"
			Expect(output).To(ContainSubstring("(line"))
		})
	})
})
