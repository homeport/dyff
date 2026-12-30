package main

import (
	"fmt"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestGendoc(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "documentation generator suite")
}

var _ = Describe("Markdown flag usage normalization", func() {
	var markdown string
	var normalized string

	BeforeEach(func() {
		markdown = "```\n"
		for _, option := range [][2]string{
			{"--short[=true|false]", "short description"},
			{"--long-flag[=true|false]", "long description"},
			{"--output string", "output description"},
		} {
			markdown += fmt.Sprintf("      %-24s %s\n", option[0], option[1])
		}
		markdown += "```\n"
	})

	JustBeforeEach(func() {
		normalized = normalizeMarkdownFlagUsages(markdown)
	})

	It("omits optional boolean values and aligns descriptions with a three-space gap", func() {
		expected := "```\n" +
			fmt.Sprintf("      %-15s   %s\n", "--short", "short description") +
			fmt.Sprintf("      %-15s   %s\n", "--long-flag", "long description") +
			fmt.Sprintf("      %-15s   %s\n", "--output string", "output description") +
			"```\n"

		Expect(normalized).To(Equal(expected))
	})
})
