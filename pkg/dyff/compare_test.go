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
	"fmt"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/homeport/dyff/pkg/dyff"

	"github.com/gonvenience/ytbx"
	yamlv3 "go.yaml.in/yaml/v3"
)

var nullNode = &yamlv3.Node{
	Kind:  yamlv3.ScalarNode,
	Tag:   "!!null",
	Value: "null",
}

var _ = Describe("Core/Compare", func() {
	Describe("Difference between YAMLs", func() {
		Context("Given two simple YAML structures", func() {
			It("should return that a string value was modified", func() {
				from := yml(`---
some:
  yaml:
    structure:
      name: foobar
      version: v1
`)

				to := yml(`---
some:
  yaml:
    structure:
      name: fOObAr
      version: v1
`)

				result, err := compare(from, to)
				Expect(err).To(BeNil())
				Expect(result).NotTo(BeNil())
				Expect(result).To(HaveLen(1))
				Expect(result[0].Details).To(HaveLen(1))
				Expect(result[0]).To(BeSameDiffAs(singleDiff("/some/yaml/structure/name", dyff.MODIFICATION, "foobar", "fOObAr")))
			})

			It("should return that an integer was modified", func() {
				from := yml(`---
some:
  yaml:
    structure:
      name: 1
      version: v1
`)

				to := yml(`---
some:
  yaml:
    structure:
      name: 2
      version: v1
`)

				result, err := compare(from, to)
				Expect(err).To(BeNil())
				Expect(result).NotTo(BeNil())
				Expect(result).To(HaveLen(1))
				Expect(result[0]).To(BeSameDiffAs(singleDiff("/some/yaml/structure/name", dyff.MODIFICATION, 1, 2)))
			})

			It("should return that different representations of true are treated as the same", func() {
				from := yml("---\nkey: true")

				to := yml("---\nkey: True")

				result, err := compare(from, to)
				Expect(err).To(BeNil())
				Expect(result).To(BeNil())
			})

			It("should return that a float was modified", func() {
				from := yml(`---
some:
  yaml:
    structure:
      name: foobar
      level: 3.14159265359
`)

				to := yml(`---
some:
  yaml:
    structure:
      name: foobar
      level: 2.7182818284
`)

				result, err := compare(from, to)
				Expect(err).To(BeNil())
				Expect(result).NotTo(BeNil())
				Expect(result).To(HaveLen(1))
				Expect(result[0]).To(BeSameDiffAs(singleDiff("/some/yaml/structure/level", dyff.MODIFICATION, 3.14159265359, 2.7182818284)))
			})

			DescribeTable("numeric scalar value comparisons",
				func(from, to string, changes int) {
					result, err := compare(yml("value: "+from), yml("value: "+to))
					Expect(err).NotTo(HaveOccurred())
					Expect(result).To(HaveLen(changes))
				},

				Entry("equivalent hexadecimal and decimal values: no diff", "0x10", "16", 0),
				Entry("equivalent digit-separated integers: no diff", "1_000", "1000", 0),
				Entry("equivalent floats with trailing zeros: no diff", "1.0", "1.00", 0),
				Entry("equivalent maximum unsigned integers: no diff", "0xffffffffffffffff", "18446744073709551615", 0),
				Entry("distinct integers beyond float precision: diff", "9007199254740992", "9007199254740993", 1),
				Entry("different float values: diff", "1.0", "1.01", 1),
				Entry("different NaN spellings: diff", "!!float .nan", "!!float .NaN", 1),
				Entry("different numeric tags: diff", "1", "1.0", 1),
				Entry("different invalid integers: diff", "!!int invalid", "!!int other", 1),
				Entry("invalid float versus zero: diff", "!!float invalid", "0.0", 1),
			)

			It("should return that a boolean was modified", func() {
				from := yml(`---
some:
  yaml:
    structure:
      name: foobar
      enabled: false
`)

				to := yml(`---
some:
  yaml:
    structure:
      name: foobar
      enabled: true
`)

				result, err := compare(from, to)
				Expect(err).To(BeNil())
				Expect(result).NotTo(BeNil())
				Expect(result).To(HaveLen(1))
				Expect(result[0]).To(BeSameDiffAs(singleDiff("/some/yaml/structure/enabled", dyff.MODIFICATION, false, true)))
			})

			It("should return that one value was added", func() {
				from := yml(`---
some:
  yaml:
    structure:
      name: foobar
`)

				to := yml(`---
some:
  yaml:
    structure:
      name: foobar
      version: v1
`)

				result, err := compare(from, to)
				Expect(err).To(BeNil())
				Expect(result).NotTo(BeNil())
				Expect(result).To(HaveLen(1))
				Expect(result[0]).To(BeSameDiffAs(singleDiff("/some/yaml/structure", dyff.ADDITION, nil, yml(`version: v1`))))
			})

			It("should return that one value was removed", func() {
				from := yml(`---
some:
  yaml:
    structure:
      name: foobar
      version: v1
`)

				to := yml(`---
some:
  yaml:
    structure:
      name: foobar
`)

				result, err := compare(from, to)
				Expect(err).To(BeNil())
				Expect(result).NotTo(BeNil())
				Expect(result).To(HaveLen(1))
				Expect(result[0]).To(BeSameDiffAs(singleDiff("/some/yaml/structure", dyff.REMOVAL, yml(`version: v1`), nil)))
			})

			It("should return two diffs if one value was removed and another one added", func() {
				from := yml(`---
some:
  yaml:
    structure:
      name: foobar
      version: v1
`)

				to := yml(`---
some:
  yaml:
    structure:
      name: foobar
      release: v1
`)

				result, err := compare(from, to)
				Expect(err).To(BeNil())
				Expect(result).NotTo(BeNil())
				Expect(result).To(HaveLen(1))
				Expect(result[0]).To(BeSameDiffAs(doubleDiff("/some/yaml/structure",
					dyff.REMOVAL, yml(`version: v1`), nil,
					dyff.ADDITION, nil, yml(`release: v1`))))
			})

			It("should ignore leading and trailing whitespace changes if configured", func() {
				from := yml(`{"foo": "bar"}`)
				to := yml(`{"foo": "bar "}`)

				diffs, err := compare(from, to, dyff.IgnoreWhitespaceChanges(true))
				Expect(err).To(BeNil())
				Expect(diffs).To(BeNil())
			})
		})

		Context("Given two YAML structures with simple lists", func() {
			It("should return that a string list entry was added", func() {
				from := yml(`---
some:
  yaml:
    structure:
      list:
      - one
      - two
`)

				to := yml(`---
some:
  yaml:
    structure:
      list:
      - one
      - two
      - three
`)

				result, err := compare(from, to)
				Expect(err).To(BeNil())
				Expect(result).NotTo(BeNil())
				Expect(result).To(HaveLen(1))
				Expect(result[0]).To(BeSameDiffAs(singleDiff("/some/yaml/structure/list", dyff.ADDITION, nil, list(`[ three ]`))))
			})

			It("should return that an integer list entry was added", func() {
				from := yml(`---
some:
  yaml:
    structure:
      list:
      - 1
      - 2
`)

				to := yml(`---
some:
  yaml:
    structure:
      list:
      - 1
      - 2
      - 3
`)

				result, err := compare(from, to)
				Expect(err).To(BeNil())
				Expect(result).NotTo(BeNil())
				Expect(result).To(HaveLen(1))
				Expect(result[0]).To(BeSameDiffAs(singleDiff("/some/yaml/structure/list", dyff.ADDITION, nil, list(`[ 3 ]`))))
			})

			It("should return that a string list entry was removed", func() {
				from := yml(`---
some:
  yaml:
    structure:
      list:
      - one
      - two
      - three
`)

				to := yml(`---
some:
  yaml:
    structure:
      list:
      - one
      - two
`)

				result, err := compare(from, to)
				Expect(err).To(BeNil())
				Expect(result).NotTo(BeNil())
				Expect(result).To(HaveLen(1))
				Expect(result[0]).To(BeSameDiffAs(singleDiff("/some/yaml/structure/list", dyff.REMOVAL, list(`[ three ]`), nil)))
			})

			It("should return that an integer list entry was removed", func() {
				from := yml(`---
some:
  yaml:
    structure:
      list:
      - 1
      - 2
      - 3
`)

				to := yml(`---
some:
  yaml:
    structure:
      list:
      - 1
      - 2
`)

				result, err := compare(from, to)
				Expect(err).To(BeNil())
				Expect(result).NotTo(BeNil())
				Expect(result).To(HaveLen(1))
				Expect(result[0]).To(BeSameDiffAs(singleDiff("/some/yaml/structure/list", dyff.REMOVAL, list(`[ 3 ]`), nil)))
			})

			It("should not return a change if only the order in a hash was changed", func() {
				from := yml(`---
list:
- enabled: true
- foo: bar
  version: 1
`)

				to := yml(`---
list:
- enabled: true
- version: 1
  foo: bar
`)

				result, err := compare(from, to)
				Expect(err).To(BeNil())
				Expect(result).To(HaveLen(0))
			})
		})

		Context("Given two YAML structures with complex content", func() {
			It("should return all differences in there", func() {
				from := yml(`---
instance_groups:
- name: web
  instances: 1
  resource_pool: concourse_resource_pool
  networks:
  - name: concourse
    static_ips: 192.168.1.1
  jobs:
  - release: concourse
    name: atc
    properties:
      postgresql_database: &atc-db atc
      external_url: http://192.168.1.100:8080
      development_mode: true
  - release: concourse
    name: tsa
    properties: {}

  - name: db
    instances: 1
    resource_pool: concourse_resource_pool
    networks: [{name: concourse}, {name: testnet}]
    persistent_disk: 10240
    jobs:
    - release: concourse
      name: postgresql
      properties:
        databases:
        - name: *atc-db
          role: atc
          password: supersecret
`)

				to := yml(`---
instance_groups:
- name: web
  instances: 1
  resource_pool: concourse_resource_pool
  networks:
  - name: concourse
    static_ips: 192.168.0.1
  jobs:
  - release: concourse
    name: atc
    properties:
      postgresql_database: &atc-db atc
      external_url: http://192.168.0.100:8080
      development_mode: false
  - release: concourse
    name: tsa
    properties: {}
  - release: custom
    name: logger

  - name: db
    instances: 2
    resource_pool: concourse_resource_pool
    networks: [{name: concourse}]
    persistent_disk: 10240
    jobs:
    - release: concourse
      name: postgresql
      properties:
        databases:
        - name: *atc-db
          role: atc
          password: "zwX#(;P=%hTfFzM["
`)

				result, err := compare(from, to)
				Expect(err).To(BeNil())
				Expect(result).NotTo(BeNil())
				Expect(result).To(HaveLen(7))
				Expect(result[0]).To(BeSameDiffAs(singleDiff("/instance_groups/name=web/networks/name=concourse/static_ips", dyff.MODIFICATION, "192.168.1.1", "192.168.0.1")))
				Expect(result[1]).To(BeSameDiffAs(singleDiff("/instance_groups/name=web/jobs", dyff.ADDITION, nil, list(`[ { release: custom, name: logger } ]`))))
				Expect(result[2]).To(BeSameDiffAs(singleDiff("/instance_groups/name=web/jobs/name=atc/properties/external_url", dyff.MODIFICATION, "http://192.168.1.100:8080", "http://192.168.0.100:8080")))
				Expect(result[3]).To(BeSameDiffAs(singleDiff("/instance_groups/name=web/jobs/name=atc/properties/development_mode", dyff.MODIFICATION, true, false)))
				Expect(result[4]).To(BeSameDiffAs(singleDiff("/instance_groups/name=web/jobs/name=db/instances", dyff.MODIFICATION, 1, 2)))
				Expect(result[5]).To(BeSameDiffAs(singleDiff("/instance_groups/name=web/jobs/name=db/networks", dyff.REMOVAL, list(`[ { name: testnet } ]`), nil)))
				Expect(result[6]).To(BeSameDiffAs(singleDiff("/instance_groups/name=web/jobs/name=db/jobs/name=postgresql/properties/databases/name=atc/password", dyff.MODIFICATION, "supersecret", "zwX#(;P=%hTfFzM[")))
			})

			It("should return even difficult ones", func() {
				from := yml(`---
resource_pools:
- name: concourse_resource_pool
  stemcell:
    name: bosh-vsphere-esxi-ubuntu-trusty-go_agent
    version: '3232.2'
  network: concourse
  cloud_properties:
    ram: 4096
    disk: 32768
    cpu: 2
    datacenters:
    - clusters:
      - CLS_PAAS_SFT_035: {resource_pool: other-vsphere-res-pool}
`)

				to := yml(`---
resource_pools:
- name: concourse_resource_pool
  stemcell:
    name: bosh-vsphere-esxi-ubuntu-trusty-go_agent
    version: '3232.2'
  network: concourse
  cloud_properties:
    ram: 4096
    disk: 32768
    cpu: 2
    datacenters:
    - clusters:
      - CLS_PAAS_SFT_035:
          resource_pool: new-vsphere-res-pool
`)

				result, err := compare(from, to)
				Expect(err).To(BeNil())
				Expect(result).NotTo(BeNil())
				Expect(result).To(HaveLen(1))
				Expect(result[0]).To(BeSameDiffAs(singleDiff("/resource_pools/name=concourse_resource_pool/cloud_properties/datacenters/0/clusters/0/CLS_PAAS_SFT_035/resource_pool", dyff.MODIFICATION, "other-vsphere-res-pool", "new-vsphere-res-pool")))
			})

			It("should return even difficult ones that cannot simply be compared", func() {
				from := yml(`---
resource_pools:
- name: concourse_resource_pool
  cloud_properties:
    datacenters:
    - clusters:
      - CLS_PAAS_SFT_035: {resource_pool: 35-vsphere-res-pool}
      - CLS_PAAS_SFT_036: {resource_pool: 36-vsphere-res-pool}
`)

				to := yml(`---
resource_pools:
- name: concourse_resource_pool
  cloud_properties:
    datacenters:
    - clusters:
      - CLS_PAAS_SFT_035: {resource_pool: 35a-vsphere-res-pool}
      - CLS_PAAS_SFT_036: {resource_pool: 36a-vsphere-res-pool}
`)

				result, err := compare(from, to)
				Expect(err).To(BeNil())
				Expect(result).NotTo(BeNil())
				Expect(result).To(HaveLen(1))
				Expect(result[0]).To(BeSameDiffAs(doubleDiff("/resource_pools/name=concourse_resource_pool/cloud_properties/datacenters/0/clusters",
					dyff.REMOVAL, list(`[ {CLS_PAAS_SFT_035: {resource_pool: 35-vsphere-res-pool}}, {CLS_PAAS_SFT_036: {resource_pool: 36-vsphere-res-pool}} ]`), nil,
					dyff.ADDITION, nil, list(`[ {CLS_PAAS_SFT_035: {resource_pool: 35a-vsphere-res-pool}}, {CLS_PAAS_SFT_036: {resource_pool: 36a-vsphere-res-pool}} ]`))))
			})
		})

		Context("Given two YAMLs with a list as the root", func() {
			It("should return the differences the same way", func() {
				from := list(`---
- name: one
  version: 1

- name: two
  version: 2

- name: three
  version: 4
`)

				to := list(`---
- name: one
  version: 1

- name: two
  version: 2

- name: three
  version: 3
`)

				result, err := compare(from, to)
				Expect(err).To(BeNil())
				Expect(result).NotTo(BeNil())
				Expect(result).To(HaveLen(1))
				Expect(result[0]).To(BeSameDiffAs(singleDiff("/name=three/version",
					dyff.MODIFICATION, 4, 3)))
			})
		})

		Context("Given two files", func() {
			It("should return differences in raw texts", func() {
				from := file(assets("raw-text/from.txt"))
				to := file(assets("raw-text/to.txt"))
				Expect(from.Documents).To(HaveLen(1))
				Expect(to.Documents).To(HaveLen(1))

				results, err := compare(from.Documents[0], to.Documents[0])
				Expect(err).To(BeNil())
				Expect(results).NotTo(BeNil())
				Expect(results).To(HaveLen(1))
			})
		})

		Context("Given two YAML files", func() {
			It("should return all differences between the files", func() {
				results, err := compare(yml("../../assets/examples/from.yml"), yml("../../assets/examples/to.yml"))
				Expect(err).To(BeNil())
				expected := []dyff.Diff{
					doubleDiff("/yaml/map",
						dyff.REMOVAL, yml(`---
stringB: fOObAr
intB: 10
floatB: 2.71
boolB: false
mapB: { key0: B, key1: B }
listB: [ B, B, B ]
`), nil,
						dyff.ADDITION, nil, yml(`---
stringY: YAML!
intY: 147
floatY: 24.0
boolY: true
mapY: { key0: Y, key1: Y }
listY: [ Yo, Yo, Yo ]
`)),

					singleDiff("/yaml/map/type-change-1", dyff.MODIFICATION, "string", 147),

					singleDiff("/yaml/map/type-change-2", dyff.MODIFICATION, "12", 12),

					singleDiff("/yaml/map/whitespaces", dyff.MODIFICATION, "Strings can  have whitespaces.", "Strings can  have whitespaces.\n\n\n"),

					doubleDiff("/yaml/simple-list",
						dyff.REMOVAL, list(`[ X, Z ]`), nil,
						dyff.ADDITION, nil, list(`[ D, E ]`)),

					doubleDiff("/yaml/named-entry-list-using-name",
						dyff.REMOVAL, list(`[ {name: X}, {name: Z} ]`), nil,
						dyff.ADDITION, nil, list(`[ {name: D}, {name: E} ]`)),

					doubleDiff("/yaml/named-entry-list-using-key",
						dyff.REMOVAL, list(`[ {key: X}, {key: Z} ]`), nil,
						dyff.ADDITION, nil, list(`[ {key: D}, {key: E} ]`)),

					doubleDiff("/yaml/named-entry-list-using-id",
						dyff.REMOVAL, list(`[ {id: X}, {id: Z} ]`), nil,
						dyff.ADDITION, nil, list(`[ {id: D}, {id: E} ]`)),
				}

				Expect(results).NotTo(BeNil())
				Expect(results).To(HaveLen(len(expected)))

				for i, result := range results {
					Expect(result).To(BeSameDiffAs(expected[i]))
				}
			})

			It("should return order changes in named entry lists (ignoring dyff.additions and dyff.removals)", func() {
				from := yml(`list: [ {name: A}, {name: C}, {name: B}, {name: D}, {name: E} ]`)
				to := yml(`list: [ {name: A}, {name: X1}, {name: B}, {name: C}, {name: D}, {name: X2} ]`)
				results, err := compare(from, to)
				Expect(err).To(BeNil())
				Expect(results).NotTo(BeNil())
				Expect(results).To(HaveLen(1))
				Expect(results[0].Details).To(HaveLen(3))
				Expect(results[0].Details[0]).To(BeEquivalentTo(dyff.Detail{
					Kind: dyff.ORDERCHANGE,
					From: dyff.AsSequenceNode("A", "C", "B", "D"),
					To:   dyff.AsSequenceNode("A", "B", "C", "D"),
				}))
			})

			It("should return changes where one of the items is null", func() {
				from := yml(`foo: null`)
				to := yml(`foo: "bar"`)
				results, err := compare(from, to)
				Expect(err).To(BeNil())
				Expect(results).NotTo(BeNil())
				Expect(results).To(HaveLen(1))
				Expect(results[0]).To(BeSameDiffAs(singleDiff(
					"/foo",
					dyff.MODIFICATION,
					nullNode,
					"bar",
				)))
			})

			It("should not return order changes in named entry lists in case the ignore option is enabled", func() {
				results, err := compare(
					yml(`list: [ {name: A}, {name: C}, {name: B}, {name: D}, {name: E} ]`),
					yml(`list: [ {name: A}, {name: B}, {name: C}, {name: D}, {name: E} ]`),
					dyff.IgnoreOrderChanges(true),
				)

				Expect(err).To(BeNil())
				Expect(results).To(HaveLen(0))
			})

			It("should return order changes in simple lists (ignoring dyff.additions and dyff.removals)", func() {
				from := yml(`list: [ A, C, B, D, E ]`)
				to := yml(`list: [ A, X1, B, C, D, X2 ]`)
				results, err := compare(from, to)
				Expect(err).To(BeNil())
				Expect(results).NotTo(BeNil())
				Expect(results).To(HaveLen(1))
				Expect(results[0].Details).To(HaveLen(3))

				actual := results[0].Details[0]
				expected := dyff.Detail{
					Kind: dyff.ORDERCHANGE,
					From: dyff.AsSequenceNode("A", "C", "B", "D"),
					To:   dyff.AsSequenceNode("A", "B", "C", "D"),
				}

				Expect(isSameDetail(actual, expected)).To(BeTrue())
			})

			It("should process simple lists independent of other compare settings", func() {
				from := yml(`list: [ A, B, C, D, E ]`)
				to := yml(`list: [ A, B, C, D, E ]`)

				results, err := compare(from, to, dyff.KubernetesEntityDetection(false))
				Expect(err).To(BeNil())
				Expect(results).To(BeNil())
			})

			It("should return all differences between the files with multiple documents", func() {
				expected := []dyff.Diff{
					singleDiff("#0/spec/template/spec/containers/name=registry/resources/limits/cpu", dyff.MODIFICATION, "100m", "1000m"),
					singleDiff("#0/spec/template/spec/containers/name=registry/resources/limits/memory", dyff.MODIFICATION, "100Mi", "10Gi"),
					singleDiff("#0/spec/template/spec/containers/name=registry/ports", dyff.ADDITION, nil, list(`[ {containerPort: 5001, name: backdoor, protocol: TCP} ]`)),
					singleDiff("#1/spec/ports", dyff.ADDITION, nil, list(`[ {name: backdoor, port: 5001, protocol: TCP} ]`)),
				}

				results, err := dyff.CompareInputFiles(file(assets("kubernetes/multi-docs/from.yml")), file(assets("kubernetes/multi-docs/to.yml")))
				Expect(err).To(BeNil())
				Expect(results).NotTo(BeNil())
				Expect(results.Diffs).NotTo(BeNil())
				Expect(results.Diffs).To(HaveLen(len(expected)))

				for i, result := range results.Diffs {
					Expect(result).To(BeSameDiffAs(expected[i]))
				}
			})

			It("should fail to compare files with different number of documents", func() {
				from := ytbx.InputFile{Location: "/ginkgo/compare/test/from", Documents: multiDoc("foo: bar", "dead: beef")}
				to := ytbx.InputFile{Location: "/ginkgo/compare/test/to", Documents: multiDoc("bar: foo")}

				_, err := dyff.CompareInputFiles(from, to)
				Expect(err).To(HaveOccurred())
			})

			It("should return differences in named lists even if no standard identifier is used", func() {
				results, err := dyff.CompareInputFiles(
					file(assets("prometheus/from.yml")),
					file(assets("prometheus/to.yml")),
				)

				Expect(err).To(BeNil())
				Expect(results).NotTo(BeNil())
				Expect(results.Diffs).NotTo(BeNil())

				expected := []dyff.Diff{
					singleDiff("/scrape_configs", dyff.ORDERCHANGE,
						[]string{
							"kubernetes-nodes",
							"kubernetes-apiservers",
							"kubernetes-cadvisor",
							"kubernetes-service-endpoints",
							"kubernetes-services",
							"kubernetes-ingresses",
							"kubernetes-pods",
						},
						[]string{
							"kubernetes-apiservers",
							"kubernetes-nodes",
							"kubernetes-cadvisor",
							"kubernetes-service-endpoints",
							"kubernetes-services",
							"kubernetes-ingresses",
							"kubernetes-pods",
						},
					),

					singleDiff("/scrape_configs/job_name=kubernetes-apiservers/scheme", dyff.MODIFICATION,
						"http",
						"https",
					),

					singleDiff("/scrape_configs/job_name=kubernetes-apiservers/relabel_configs/0/regex", dyff.MODIFICATION,
						"default;kubernetes;http",
						"default;kubernetes;https",
					),
				}

				Expect(results.Diffs).To(HaveLen(len(expected)))
				for i, diff := range results.Diffs {
					Expect(diff).To(BeSameDiffAs(expected[i]))
				}
			})

			It("should fail to find the non-standard identifier if the threshold is too high", func() {
				report, err := dyff.CompareInputFiles(
					file(assets("prometheus/from.yml")),
					file(assets("prometheus/to.yml")),
					dyff.NonStandardIdentifierGuessCountThreshold(8),
				)

				Expect(err).To(BeNil())
				Expect(report).NotTo(BeNil())
				Expect(report.Diffs).NotTo(BeNil())

				var orderChangeDiffs = 0
				for _, diff := range report.Diffs {
					for _, detail := range diff.Details {
						if detail.Kind == dyff.ORDERCHANGE {
							orderChangeDiffs++
						}
					}
				}

				Expect(orderChangeDiffs).To(BeEquivalentTo(0))
			})

			It("should filter my report based on set of paths", func() {
				pathString := "/yaml/map/foobar"

				report := dyff.Report{Diffs: []dyff.Diff{
					singleDiff(pathString, dyff.ADDITION, nil, "foobar"),
					singleDiff("/yaml/map/barfoo", dyff.ADDITION, nil, "barfoo"),
				}}

				Expect(report.Filter()).To(BeEquivalentTo(report))
				Expect(report.Filter(pathString)).To(BeEquivalentTo(dyff.Report{Diffs: []dyff.Diff{
					singleDiff(pathString, dyff.ADDITION, nil, "foobar"),
				}}))

				Expect(report.Filter("/does/not/exist")).To(BeEquivalentTo(dyff.Report{}))
			})

			It("should filter my report based on set of regular expressions", func() {
				pathString := "/yaml/map/foobar"

				report := dyff.Report{Diffs: []dyff.Diff{
					singleDiff(pathString, dyff.ADDITION, nil, "foobar"),
					singleDiff("/yaml/map/barfoo", dyff.ADDITION, nil, "barfoo"),
				}}

				Expect(report.FilterRegexp()).To(BeEquivalentTo(report))
				Expect(report.FilterRegexp("foobar")).To(BeEquivalentTo(dyff.Report{Diffs: []dyff.Diff{
					singleDiff(pathString, dyff.ADDITION, nil, "foobar"),
				}}))

				Expect(report.FilterRegexp("/does/not/exist")).To(BeEquivalentTo(dyff.Report{}))
			})

			It("should exclude my report based on regular expressions", func() {
				pathString := "/yaml/map/foobar"

				report := dyff.Report{Diffs: []dyff.Diff{
					singleDiff(pathString, dyff.ADDITION, nil, "foobar"),
					singleDiff("/yaml/map/barfoo", dyff.ADDITION, nil, "barfoo"),
				}}

				Expect(report.ExcludeRegexp()).To(BeEquivalentTo(report))
				Expect(report.ExcludeRegexp("barfoo")).To(BeEquivalentTo(dyff.Report{Diffs: []dyff.Diff{
					singleDiff(pathString, dyff.ADDITION, nil, "foobar"),
				}}))

				Expect(report.ExcludeRegexp("/does/not/exist")).To(BeEquivalentTo(report))
			})

			It("should ignore changes in values", func() {
				report := dyff.Report{Diffs: []dyff.Diff{
					singleDiff("/yaml/map/add", dyff.ADDITION, nil, "added"),
					singleDiff("/yaml/map/removed", dyff.REMOVAL, nil, "removed"),
					singleDiff("/yaml/map/changed", dyff.MODIFICATION, "foobar", "barfoo"),
				}}

				Expect(report.IgnoreValueChanges()).To(BeEquivalentTo(dyff.Report{Diffs: []dyff.Diff{
					singleDiff("/yaml/map/add", dyff.ADDITION, nil, "added"),
					singleDiff("/yaml/map/removed", dyff.REMOVAL, nil, "removed"),
				}}))
			})

			It("should format strings to rule out formatting differences", func() {
				report, err := dyff.CompareInputFiles(
					file(assets("format-json-strings/from.yml")),
					file(assets("format-json-strings/to.yml")),
					dyff.FormatStrings(true),
				)

				Expect(err).ToNot(HaveOccurred())
				Expect(report).NotTo(BeNil())
				Expect(report.Diffs).To(HaveLen(0))
			})

			DescribeTable("block scalar trailing newline comparisons",
				func(fromYAML, toYAML string, chomp bool, expectedDiffs int) {
					from := ytbx.InputFile{Location: "from", Documents: multiDoc(fromYAML)}
					to := ytbx.InputFile{Location: "to", Documents: multiDoc(toYAML)}

					report, err := dyff.CompareInputFiles(from, to, dyff.ChompBlockScalars(chomp))
					Expect(err).ToNot(HaveOccurred())
					Expect(report.Diffs).To(HaveLen(expectedDiffs))
				},

				Entry("chomps clipped literal scalar newline", "value: |-\n  text\n", "value: |\n  text\n", true, 0),
				Entry("chomps kept literal scalar newlines", "value: |-\n  text\n", "value: |+\n  text\n\n\n", true, 0),
				Entry("chomps kept folded scalar newlines", "value: >-\n  text\n", "value: >+\n  text\n\n\n", true, 0),
				Entry("chomps explicitly tagged literal scalar newlines", "value: !!str |-\n  text\n", "value: !!str |+\n  text\n\n\n", true, 0),
				Entry("chomps explicitly tagged folded scalar newlines", "value: !!str >-\n  text\n", "value: !!str >+\n  text\n\n\n", true, 0),
				Entry("preserves trailing newline differences when disabled", "value: |-\n  text\n", "value: |\n  text\n", false, 1),
			)
		})

		Context("change root for comparison", func() {
			It("should change the root of an input file", func() {
				from := ytbx.InputFile{Location: "/ginkgo/compare/test/from", Documents: multiDoc(`---
a: foo
---
b: bar
`)}

				to := ytbx.InputFile{Location: "/ginkgo/compare/test/to", Documents: multiDoc(`{
"items": [
  {"a": "Foo"},
  {"b": "Bar"}
]
}`)}

				err := dyff.ChangeRoot(&to, "/items", false, true)
				if err != nil {
					Fail(err.Error())
				}

				results, err := dyff.CompareInputFiles(from, to)
				Expect(err).To(BeNil())

				expected := []dyff.Diff{
					singleDiff("#0/a", dyff.MODIFICATION, "foo", "Foo"),
					singleDiff("#1/b", dyff.MODIFICATION, "bar", "Bar"),
				}

				Expect(results.Diffs).To(HaveLen(len(expected)))
				for i, result := range results.Diffs {
					Expect(result).To(BeSameDiffAs(expected[i]))
				}
			})
		})

		Context("Given lists without identifiers and the index list compare style", func() {
			var (
				indexStyle = dyff.CompareListsBy(dyff.ListCompareStyleIndex)

				from = `l: [ {x: 1, m: [ a, b ]}, {x: 2, m: [ c ]} ]`
				to   = `l: [ {x: 1, m: [ z, a, b ]}, {x: 2, m: [ c ]} ]`
			)

			It("should compare entries by position and point to the changed nested value", func() {
				results, err := compare(yml(from), yml(to), indexStyle)
				Expect(err).To(BeNil())
				Expect(results).To(HaveLen(1))
				Expect(results[0]).To(BeSameDiffAs(singleDiff("/l/0/m", dyff.ADDITION, nil, list(`[ z ]`))))
			})

			It("should keep reporting whole entries with the default style", func() {
				results, err := compare(yml(from), yml(to))
				Expect(err).To(BeNil())
				Expect(results).To(HaveLen(1))
				Expect(results[0]).To(BeSameDiffAs(dyff.Diff{
					Path: path("/l"),
					Details: []dyff.Detail{
						{Kind: dyff.REMOVAL, From: list(`[ {x: 1, m: [ a, b ]} ]`)},
						{Kind: dyff.ADDITION, To: list(`[ {x: 1, m: [ z, a, b ]} ]`)},
					},
				}))
			})

			It("should treat the safe style the same as the default", func() {
				explicit, err := compare(yml(from), yml(to), dyff.CompareListsBy(dyff.ListCompareStyleSafe))
				Expect(err).To(BeNil())

				implicit, err := compare(yml(from), yml(to))
				Expect(err).To(BeNil())

				Expect(explicit).To(HaveLen(len(implicit)))
				Expect(explicit[0]).To(BeSameDiffAs(implicit[0]))
			})

			It("should reach changes in lists nested in lists", func() {
				results, err := compare(
					yml(`l: [ {i: [ {y: 1, m: [ a ]}, {y: 2} ]}, {i: [ {y: 3} ]} ]`),
					yml(`l: [ {i: [ {y: 1, m: [ z, a ]}, {y: 2} ]}, {i: [ {y: 3} ]} ]`),
					indexStyle,
				)

				Expect(err).To(BeNil())
				Expect(results).To(HaveLen(1))
				Expect(results[0]).To(BeSameDiffAs(singleDiff("/l/0/i/0/m", dyff.ADDITION, nil, list(`[ z ]`))))
			})

			It("should fall back to the default behavior for lists with different length", func() {
				results, err := compare(
					yml(`l: [ {x: 1}, {x: 2} ]`),
					yml(`l: [ {x: 0}, {x: 1}, {x: 2} ]`),
					indexStyle,
				)

				Expect(err).To(BeNil())
				Expect(results).To(HaveLen(1))
				Expect(results[0]).To(BeSameDiffAs(singleDiff("/l", dyff.ADDITION, nil, list(`[ {x: 0} ]`))))
			})

			It("should fall back to the default behavior for lists of scalar values", func() {
				results, err := compare(
					yml(`l: [ a, b, c ]`),
					yml(`l: [ a, z, b, c ]`),
					indexStyle,
				)

				Expect(err).To(BeNil())
				Expect(results).To(HaveLen(1))
				Expect(results[0]).To(BeSameDiffAs(singleDiff("/l", dyff.ADDITION, nil, list(`[ z ]`))))
			})

			It("should fall back to the default behavior for entries of different kinds", func() {
				results, err := compare(
					yml(`l: [ {x: 1}, foo ]`),
					yml(`l: [ {x: 1}, bar ]`),
					indexStyle,
				)

				Expect(err).To(BeNil())
				Expect(results).To(HaveLen(1))
				Expect(results[0].Path.String()).To(Equal("/l"))
			})

			It("should not override identifier based matching", func() {
				results, err := compare(
					yml(`l: [ {name: A, v: 1}, {name: B, v: 2} ]`),
					yml(`l: [ {name: B, v: 2}, {name: A, v: 3} ]`),
					indexStyle,
				)

				Expect(err).To(BeNil())
				Expect(results).To(ContainElement(BeSameDiffAs(singleDiff("/l/name=A/v", dyff.MODIFICATION, 1, 3))))
			})
		})

		Context("two YAML structures with Kubernetes lists", func() {
			It("should identify individual list entries based on the nested name field in the respective entry metadata", func() {
				from, to := loadFiles(
					assets("kubernetes", "lists", "from.yml"),
					assets("kubernetes", "lists", "to.yml"),
				)

				results, err := dyff.CompareInputFiles(from, to, dyff.KubernetesEntityDetection(true))
				Expect(err).ToNot(HaveOccurred())

				Expect(results.Diffs).To(HaveLen(2))
				Expect(results.Diffs[0]).To(BeSameDiffAs(singleDiff(
					"#0/items",
					dyff.ORDERCHANGE,
					dyff.AsSequenceNode("v1/Pod/foobar/foo-2", "v1/Pod/foobar/foo-1"),
					dyff.AsSequenceNode("v1/Pod/foobar/foo-1", "v1/Pod/foobar/foo-2"),
				)))
				Expect(results.Diffs[1]).To(BeSameDiffAs(singleDiff(
					"/items/resource=v1\\/Pod\\/foobar\\/foo-1/metadata/labels/foo",
					dyff.MODIFICATION,
					"bAr",
					"bar",
				)))
			})

			It("should detect Kubernetes items by their apiVersion, kind, and name", func() {
				from, to := loadFiles(
					assets("kubernetes", "lists-versioned-crds", "from.yml"),
					assets("kubernetes", "lists-versioned-crds", "to.yml"),
				)

				results, err := dyff.CompareInputFiles(from, to, dyff.KubernetesEntityDetection(true))
				Expect(err).ToNot(HaveOccurred())

				Expect(results.Diffs).To(HaveLen(1))
				Expect(results.Diffs[0]).To(BeSameDiffAs(singleDiff(
					"#0/items",
					dyff.ORDERCHANGE,
					dyff.AsSequenceNode("v2/kindv2/item", "v1/kindv1/item"),
					dyff.AsSequenceNode("v1/kindv1/item", "v2/kindv2/item"),
				)))
			})
		})

		Context("Kubernetes resources that appear more than once", func() {
			const configMap = `{"apiVersion": "v1", "kind": "ConfigMap", "metadata": {"name": "x"}, "data": {"key": "%s"}}`

			docs := func(values ...string) ytbx.InputFile {
				var resources []string
				for _, value := range values {
					resources = append(resources, fmt.Sprintf(configMap, value))
				}

				return ytbx.InputFile{Documents: multiDoc(resources...)}
			}

			resourceList := func(values ...string) *yamlv3.Node {
				var resources []string
				for _, value := range values {
					resources = append(resources, fmt.Sprintf(configMap, value))
				}

				return yml(`{"items": [` + strings.Join(resources, ", ") + `]}`)
			}

			It("should find a change in any of the documents", func() {
				for idx, to := range []ytbx.InputFile{docs("new", "b", "c"), docs("a", "new", "c"), docs("a", "b", "new")} {
					result, err := dyff.CompareInputFiles(docs("a", "b", "c"), to)
					Expect(err).ToNot(HaveOccurred())
					Expect(result.Diffs).To(HaveLen(1))
					Expect(result.Diffs[0].Path.DocumentIdx).To(Equal(idx))
					Expect(result.Diffs[0].Details).To(HaveLen(1))
					Expect(result.Diffs[0].Details[0].From.Value).To(Equal([]string{"a", "b", "c"}[idx]))
					Expect(result.Diffs[0].Details[0].To.Value).To(Equal("new"))
				}
			})

			It("should find a document that was added or removed", func() {
				result, err := dyff.CompareInputFiles(docs("a"), docs("a", "b"))
				Expect(err).ToNot(HaveOccurred())
				Expect(result.Diffs).To(HaveLen(1))
				Expect(result.Diffs[0].Details[0].Kind).To(Equal(dyff.ADDITION))

				result, err = dyff.CompareInputFiles(docs("a", "b"), docs("a"))
				Expect(err).ToNot(HaveOccurred())
				Expect(result.Diffs).To(HaveLen(1))
				Expect(result.Diffs[0].Details[0].Kind).To(Equal(dyff.REMOVAL))
			})

			It("should compare list entries by their content", func() {
				result, err := compare(resourceList("a", "b"), resourceList("a", "b"), dyff.KubernetesEntityDetection(true))
				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(BeEmpty())

				result, err = compare(resourceList("a", "b"), resourceList("a", "new"), dyff.KubernetesEntityDetection(true))
				Expect(err).ToNot(HaveOccurred())
				Expect(result).To(HaveLen(1))
				Expect(result[0]).To(BeSameDiffAs(doubleDiff("/items",
					dyff.REMOVAL, yml(fmt.Sprintf("["+configMap+"]", "b")), nil,
					dyff.ADDITION, nil, yml(fmt.Sprintf("["+configMap+"]", "new")),
				)))
			})
		})

		Context("checking known/reported compare issues", func() {
			It("should not return order change differences in case the named-entry list does not have unique identifiers", func() {
				from, to, err := ytbx.LoadFiles("../../assets/issues/issue-38/from.yml", "../../assets/issues/issue-38/to.yml")
				Expect(err).To(BeNil())
				Expect(from).ToNot(BeNil())
				Expect(to).ToNot(BeNil())

				results, err := dyff.CompareInputFiles(from, to)
				Expect(err).ToNot(HaveOccurred())
				Expect(results).ToNot(BeNil())

				Expect(results.Diffs).To(HaveLen(0))
			})

			It("should process files with YAML anchors", func() {
				from, to, err := ytbx.LoadFiles("../../assets/issues/issue-76/from.yml", "../../assets/issues/issue-76/to.yml")
				Expect(err).To(BeNil())
				Expect(from).ToNot(BeNil())
				Expect(to).ToNot(BeNil())

				results, err := dyff.CompareInputFiles(from, to)
				Expect(err).ToNot(HaveOccurred())
				Expect(results).ToNot(BeNil())

				Expect(results.Diffs).To(HaveLen(2))
			})

			It("should treat the string content as-is with no evaluation", func() {
				from, to, err := ytbx.LoadFiles("../../assets/issues/issue-132/from.yml", "../../assets/issues/issue-132/to.yml")
				Expect(err).To(BeNil())
				Expect(from).ToNot(BeNil())
				Expect(to).ToNot(BeNil())

				results, err := dyff.CompareInputFiles(from, to)
				Expect(err).ToNot(HaveOccurred())
				Expect(results).ToNot(BeNil())

				Expect(results.Diffs[0].Details[0].From.Value).To(Equal("%{one}"))
				Expect(results.Diffs[1].Details[0].To.Value).To(Equal("%{two}"))
			})

			It("should detect change in simple list in case a duplicate entry is introduced or removed", func() {
				from, to, err := ytbx.LoadFiles("../../assets/issues/issue-143/from.json", "../../assets/issues/issue-143/to.json")
				Expect(err).To(BeNil())
				Expect(from).ToNot(BeNil())
				Expect(to).ToNot(BeNil())

				results, err := dyff.CompareInputFiles(from, to)
				Expect(err).ToNot(HaveOccurred())
				Expect(results).ToNot(BeNil())
				Expect(results.Diffs).ToNot(HaveLen(0))
			})

			It("should detect order changes in simple lists with duplicate entries", func() {
				from := ytbx.InputFile{Location: "/ginkgo/compare/test/from", Documents: multiDoc(`{ "keys": [ "value1", "value2", "value1", "value2" ] }`)}
				to := ytbx.InputFile{Location: "/ginkgo/compare/test/to", Documents: multiDoc(`{ "keys": [ "value1", "value1", "value2", "value2" ] }`)}

				results, err := dyff.CompareInputFiles(from, to)
				Expect(err).ToNot(HaveOccurred())
				Expect(results).ToNot(BeNil())

				Expect(results.Diffs).To(HaveLen(1))
				Expect(results.Diffs[0]).To(BeSameDiffAs(singleDiff(
					"/keys",
					dyff.ORDERCHANGE,
					dyff.AsSequenceNode("value1", "value2", "value1", "value2"),
					dyff.AsSequenceNode("value1", "value1", "value2", "value2"),
				)))
			})

			It("should ignore order changes when comparing list entries that are lists itself", func() {
				from, to, err := ytbx.LoadFiles("../../assets/issues/issue-125/from.json", "../../assets/issues/issue-125/to.json")
				Expect(err).To(BeNil())
				Expect(from).ToNot(BeNil())
				Expect(to).ToNot(BeNil())

				results, err := dyff.CompareInputFiles(from, to, dyff.IgnoreOrderChanges(false))
				Expect(err).ToNot(HaveOccurred())
				Expect(results).ToNot(BeNil())
				Expect(results.Diffs).ToNot(HaveLen(0))

				results, err = dyff.CompareInputFiles(from, to, dyff.IgnoreOrderChanges(true))
				Expect(err).ToNot(HaveOccurred())
				Expect(results).ToNot(BeNil())
				Expect(results.Diffs).To(HaveLen(0))
			})

			It("should work with non-standard identifier containing dots and slashes in named entry lists", func() {
				from, to, err := ytbx.LoadFiles(assets("issues/issue-605/from.yml"), assets("issues/issue-605/to.yml"))
				Expect(err).ToNot(HaveOccurred())
				Expect(from).ToNot(BeNil())
				Expect(to).ToNot(BeNil())

				results, err := dyff.CompareInputFiles(from, to)
				Expect(err).ToNot(HaveOccurred())
				Expect(results).ToNot(BeNil())
				Expect(results.Diffs).To(HaveLen(0))
			})

			It("should differentiate correctly between number as string and number", func() {
				from, to, err := ytbx.LoadFiles(assets("issues/issue-580/from.yml"), assets("issues/issue-580/to.yml"))
				Expect(err).ToNot(HaveOccurred())
				Expect(from).ToNot(BeNil())
				Expect(to).ToNot(BeNil())

				results, err := dyff.CompareInputFiles(from, to)
				Expect(err).ToNot(HaveOccurred())
				Expect(results).ToNot(BeNil())
				Expect(results.Diffs).To(HaveLen(1))
			})

			It("should not report changes in unchanged maps and lists in simple lists", func() {
				from := yml("{list: [{port: 8080}, {debug: true}, [1, 2], [null]]}")
				to := yml("{list: [{port: 8080}, {debug: true}, [1, 2], [null]]}")

				results, err := compare(from, to)
				Expect(err).ToNot(HaveOccurred())
				Expect(results).To(BeEmpty())
			})

			It("should notice a number-to-string type change inside a map in a simple list", func() {
				from := yml("{list: [{port: 8080}, {debug: true}, [1, 2], [null]]}")
				to := yml(`{list: [{port: "8080"}, {debug: true}, [1, 2], [null]]}`)

				results, err := compare(from, to)
				Expect(err).ToNot(HaveOccurred())
				Expect(results).To(HaveLen(1))
				Expect(results[0].Details).To(HaveLen(2))
			})

			It("should notice a boolean-to-string type change inside a map in a simple list", func() {
				from := yml("{list: [{port: 8080}, {debug: true}, [1, 2], [null]]}")
				to := yml(`{list: [{port: 8080}, {debug: "true"}, [1, 2], [null]]}`)

				results, err := compare(from, to)
				Expect(err).ToNot(HaveOccurred())
				Expect(results).To(HaveLen(1))
				Expect(results[0].Details).To(HaveLen(2))
			})

			It("should notice a number-to-string type change inside a nested list in a simple list", func() {
				from := yml("{list: [{port: 8080}, {debug: true}, [1, 2], [null]]}")
				to := yml(`{list: [{port: 8080}, {debug: true}, [1, "2"], [null]]}`)

				results, err := compare(from, to)
				Expect(err).ToNot(HaveOccurred())
				Expect(results).To(HaveLen(1))
				Expect(results[0].Details).To(HaveLen(2))
			})

			It("should notice a null-to-string type change inside a nested list in a simple list", func() {
				from := yml("{list: [{port: 8080}, {debug: true}, [1, 2], [null]]}")
				to := yml(`{list: [{port: 8080}, {debug: true}, [1, 2], ["null"]]}`)

				results, err := compare(from, to)
				Expect(err).ToNot(HaveOccurred())
				Expect(results).To(HaveLen(1))
				Expect(results[0].Details).To(HaveLen(2))
			})

			It("should compare map keys inside of simple lists by their text", func() {
				results, err := compare(
					yml(`{list: [{1: a}, {2: b}]}`),
					yml(`{list: [{"1": a}, {"2": b}]}`),
				)
				Expect(err).ToNot(HaveOccurred())
				Expect(results).To(BeEmpty())
			})

			It("should threat an empty file as an empty document (null scalar)", func() {
				from, to, err := ytbx.LoadFiles(assets("edge/empty/from.yml"), assets("edge/empty/to.yml"))
				Expect(err).ToNot(HaveOccurred())
				Expect(from).ToNot(BeNil())
				Expect(to).ToNot(BeNil())

				results, err := dyff.CompareInputFiles(from, to)
				Expect(err).ToNot(HaveOccurred())
				Expect(results).ToNot(BeNil())
				Expect(results.Diffs).To(HaveLen(2))
			})
		})

		Context("input files containing Kubernetes resources", func() {
			It("should return order change differences in YAML files with Kubernetes resources", func() {
				from, to, err := ytbx.LoadFiles(assets("issues", "issue-184", "from.yml"), assets("issues", "issue-184", "to.yml"))
				Expect(err).To(BeNil())
				Expect(from).ToNot(BeNil())
				Expect(to).ToNot(BeNil())

				results, err := dyff.CompareInputFiles(from, to)
				Expect(err).ToNot(HaveOccurred())
				Expect(results).ToNot(BeNil())

				Expect(results.Diffs).To(HaveLen(1))
			})

			It("should report that a document was added", func() {
				from := ytbx.InputFile{
					Location: "/ginkgo/compare/test/from",
					Documents: multiDoc(
						`{"apiVersion": "apps/v1", "kind": "Deployment", "metadata": {"name": "x"}}`,
					),
				}

				to := ytbx.InputFile{
					Location: "/ginkgo/compare/test/to",
					Documents: multiDoc(
						`{"apiVersion": "apps/v1", "kind": "Deployment", "metadata": {"name": "x"}}`,
						`{"apiVersion": "v1", "kind": "Service", "metadata": {"name": "y"}}`,
					),
				}

				result, err := dyff.CompareInputFiles(from, to)
				Expect(err).NotTo(HaveOccurred())

				Expect(result.Diffs).To(HaveLen(1))
				Expect(result.Diffs[0].Details).To(HaveLen(1))
				Expect(result.Diffs[0].Details[0].Kind).To(Equal(dyff.ADDITION))
			})

			It("should report that a document was removed", func() {
				from := ytbx.InputFile{
					Location: "/ginkgo/compare/test/from",
					Documents: multiDoc(
						`{"apiVersion": "apps/v1", "kind": "Deployment", "metadata": {"name": "x"}}`,
						`{"apiVersion": "v1", "kind": "Service", "metadata": {"name": "y"}}`,
					),
				}

				to := ytbx.InputFile{
					Location: "/ginkgo/compare/test/to",
					Documents: multiDoc(
						`{"apiVersion": "apps/v1", "kind": "Deployment", "metadata": {"name": "x"}}`,
					),
				}

				result, err := dyff.CompareInputFiles(from, to)
				Expect(err).NotTo(HaveOccurred())

				Expect(result.Diffs).To(HaveLen(1))
				Expect(result.Diffs[0].Details).To(HaveLen(1))
				Expect(result.Diffs[0].Details[0].Kind).To(Equal(dyff.REMOVAL))
			})

			It("should omit nil/empty documents", func() {
				from := ytbx.InputFile{
					Location: "/ginkgo/compare/test/from",
					Documents: multiDoc(
						`{"apiVersion": "apps/v1", "kind": "Deployment", "metadata": {"name": "x"}}`,
						`{"apiVersion": "v1", "kind": "Service", "metadata": {"name": "y"}}`,
					),
				}

				to := ytbx.InputFile{
					Location: "/ginkgo/compare/test/to",
					Documents: multiDoc(
						`{"apiVersion": "apps/v1", "kind": "Deployment", "metadata": {"name": "x"}}`,
						``,
						`{"apiVersion": "v1", "kind": "Service", "metadata": {"name": "y"}}`,
						``,
					),
				}

				result, err := dyff.CompareInputFiles(from, to)
				Expect(err).NotTo(HaveOccurred())
				Expect(result.Diffs).To(HaveLen(0))
			})
		})

		Context("input files containing ConfigMaps and Secrets with embedded documents", func() {
			var compareEmbeddedDocumentsReport = func(from, to string, options ...dyff.CompareOption) dyff.Report {
				report, err := dyff.CompareInputFiles(
					ytbx.InputFile{Location: "/ginkgo/compare/test/from", Documents: multiDoc(from)},
					ytbx.InputFile{Location: "/ginkgo/compare/test/to", Documents: multiDoc(to)},
					options...,
				)
				Expect(err).ToNot(HaveOccurred())
				return report
			}

			var compareEmbeddedDocuments = func(from, to string, options ...dyff.CompareOption) []string {
				var paths []string
				for _, diff := range compareEmbeddedDocumentsReport(from, to, options...).Diffs {
					paths = append(paths, diff.Path.ToGoPatchStyle())
				}

				return paths
			}

			var configMap = func(key, content string) string {
				return fmt.Sprintf("{apiVersion: v1, kind: ConfigMap, metadata: {name: x}, data: {%q: %q}}", key, content)
			}

			It("should compare YAML files in a ConfigMap as structured data", func() {
				Expect(compareEmbeddedDocuments(
					configMap("config.yaml", "# comment\nserver:\n  port: 8080\n  host: a\n"),
					configMap("config.yaml", "server: {host: a, port: 9090}\n"),
					dyff.ParseEmbeddedDocuments(true),
				)).To(Equal([]string{"/data/config.yaml/server/port"}))
			})

			It("should compare JSON files in a ConfigMap as structured data", func() {
				Expect(compareEmbeddedDocuments(
					configMap("dashboard.json", `{"panels": [{"id": 1, "title": "CPU"}]}`),
					configMap("dashboard.json", "{\n  \"panels\": [\n    {\"id\": 1, \"title\": \"Memory\"}\n  ]\n}"),
					dyff.ParseEmbeddedDocuments(true),
				)).To(Equal([]string{"/data/dashboard.json/panels/id=1/title"}))
			})

			It("should compare YAML files in a Secret's stringData as structured data", func() {
				Expect(compareEmbeddedDocuments(
					`{apiVersion: v1, kind: Secret, metadata: {name: x}, stringData: {"creds.yml": "user: a"}}`,
					`{apiVersion: v1, kind: Secret, metadata: {name: x}, stringData: {"creds.yml": "user: b"}}`,
					dyff.ParseEmbeddedDocuments(true),
				)).To(Equal([]string{"/stringData/creds.yml/user"}))
			})

			It("should compare as text when the option is not set", func() {
				Expect(compareEmbeddedDocuments(
					configMap("config.yaml", "port: 8080"),
					configMap("config.yaml", "port: 9090"),
				)).To(Equal([]string{"/data/config.yaml"}))
			})

			It("should compare as text when the key has no YAML or JSON extension", func() {
				Expect(compareEmbeddedDocuments(
					configMap("config.txt", "port: 8080"),
					configMap("config.txt", "port: 9090"),
					dyff.ParseEmbeddedDocuments(true),
				)).To(Equal([]string{"/data/config.txt"}))
			})

			It("should compare as text when the document is not a ConfigMap or Secret", func() {
				Expect(compareEmbeddedDocuments(
					`{apiVersion: v1, kind: Pod, metadata: {name: x}, data: {"config.yaml": "port: 8080"}}`,
					`{apiVersion: v1, kind: Pod, metadata: {name: x}, data: {"config.yaml": "port: 9090"}}`,
					dyff.ParseEmbeddedDocuments(true),
				)).To(Equal([]string{"/data/config.yaml"}))
			})

			It("should compare as text when one side does not parse", func() {
				Expect(compareEmbeddedDocuments(
					configMap("config.yaml", "port: 8080"),
					configMap("config.yaml", "port: [9090"),
					dyff.ParseEmbeddedDocuments(true),
				)).To(Equal([]string{"/data/config.yaml"}))
			})

			It("should compare as text when an embedded document is a plain string", func() {
				Expect(compareEmbeddedDocuments(
					configMap("config.yaml", "just text"),
					configMap("config.yaml", "other text"),
					dyff.ParseEmbeddedDocuments(true),
				)).To(Equal([]string{"/data/config.yaml"}))
			})

			It("should compare an embedded value with several documents as a document list", func() {
				Expect(compareEmbeddedDocuments(
					configMap("config.yaml", "{name: a, x: 1}\n---\n{name: b, x: 2}\n"),
					configMap("config.yaml", "{name: a, x: 1}\n---\n{name: b, x: 3}\n"),
					dyff.ParseEmbeddedDocuments(true),
				)).To(Equal([]string{"/data/config.yaml/name=b/x"}))
			})

			It("should compare a single document with several as document lists", func() {
				report := compareEmbeddedDocumentsReport(
					configMap("config.yaml", "a: 1\n"),
					configMap("config.yaml", "a: 1\n---\nb: 2\n"),
					dyff.ParseEmbeddedDocuments(true),
				)

				Expect(report.Diffs).To(HaveLen(1))
				Expect(report.Diffs[0].Path.ToGoPatchStyle()).To(Equal("/data/config.yaml"))
				Expect(report.Diffs[0].Details).To(HaveLen(1))
				Expect(report.Diffs[0].Details[0].Kind).To(Equal(dyff.ADDITION))
			})

			It("should compare map-to-list and list-to-map changes structurally", func() {
				for _, pair := range [][2]string{{"a: 1", "- a\n- b"}, {"- a\n- b", "a: 1"}} {
					report := compareEmbeddedDocumentsReport(configMap("config.yaml", pair[0]), configMap("config.yaml", pair[1]), dyff.ParseEmbeddedDocuments(true))
					Expect(report.Diffs).To(HaveLen(1))
					Expect(report.Diffs[0].Path.ToGoPatchStyle()).To(Equal("/data/config.yaml"))
					Expect(report.Diffs[0].Details[0].Kind).To(Equal(dyff.MODIFICATION))
				}
			})

			It("should skip leading and trailing empty YAML documents", func() {
				for _, pair := range [][2]string{{"---\na: 1", "---\na: 2"}, {"a: 1\n---\n", "a: 2\n---\n"}} {
					Expect(compareEmbeddedDocuments(configMap("config.yaml", pair[0]), configMap("config.yaml", pair[1]), dyff.ParseEmbeddedDocuments(true))).To(Equal([]string{"/data/config.yaml/a"}))
				}
			})

			It("should fall back to text when all YAML documents are empty", func() {
				Expect(compareEmbeddedDocuments(configMap("config.yaml", "---\n---\n"), configMap("config.yaml", "---\n"), dyff.ParseEmbeddedDocuments(true))).To(Equal([]string{"/data/config.yaml"}))
			})

			It("should compare ConfigMaps nested in a Kubernetes List", func() {
				from := `{apiVersion: v1, kind: List, items: [{apiVersion: v1, kind: ConfigMap, metadata: {name: x}, data: {"config.yaml": "port: 8080"}}]}`
				to := `{apiVersion: v1, kind: List, items: [{apiVersion: v1, kind: ConfigMap, metadata: {name: x}, data: {"config.yaml": "port: 9090"}}]}`
				Expect(compareEmbeddedDocuments(from, to, dyff.ParseEmbeddedDocuments(true))).To(ContainElement(ContainSubstring("data/config.yaml/port")))
			})

			It("should keep nested non-ConfigMaps as text", func() {
				from := `{apiVersion: v1, kind: List, items: [{apiVersion: v1, kind: Pod, metadata: {name: x}, data: {"config.yaml": "port: 8080"}}]}`
				to := `{apiVersion: v1, kind: List, items: [{apiVersion: v1, kind: Pod, metadata: {name: x}, data: {"config.yaml": "port: 9090"}}]}`
				Expect(compareEmbeddedDocuments(from, to, dyff.ParseEmbeddedDocuments(true))).To(ContainElement(ContainSubstring("data/config.yaml")))
			})

			It("should compare Secret.data base64-encoded YAML structurally", func() {
				from := `{apiVersion: v1, kind: Secret, metadata: {name: x}, data: {"config.yaml": "cG9ydDogODA4MA=="}}`
				to := `{apiVersion: v1, kind: Secret, metadata: {name: x}, data: {"config.yaml": "cG9ydDogOTA5MA=="}}`
				Expect(compareEmbeddedDocuments(from, to, dyff.ParseEmbeddedDocuments(true))).To(Equal([]string{"/data/config.yaml/port"}))
			})

			It("should fall back to text for invalid base64 Secret.data", func() {
				from := `{apiVersion: v1, kind: Secret, metadata: {name: x}, data: {"config.yaml": "not-base64"}}`
				to := `{apiVersion: v1, kind: Secret, metadata: {name: x}, data: {"config.yaml": "also-invalid"}}`
				Expect(compareEmbeddedDocuments(from, to, dyff.ParseEmbeddedDocuments(true))).To(Equal([]string{"/data/config.yaml"}))
			})

			It("should recognize yml and uppercase document extensions", func() {
				for _, key := range []string{"config.yml", "config.YAML"} {
					Expect(compareEmbeddedDocuments(configMap(key, "port: 8080"), configMap(key, "port: 9090"), dyff.ParseEmbeddedDocuments(true))).To(Equal([]string{"/data/" + key + "/port"}))
				}
			})

			It("should compare base64-encoded Secret JSON structurally", func() {
				from := `{apiVersion: v1, kind: Secret, metadata: {name: x}, data: {"config.json": "eyJwb3J0Ijo4MDgwfQ=="}}`
				to := `{apiVersion: v1, kind: Secret, metadata: {name: x}, data: {"config.json": "eyJwb3J0Ijo5MDkwfQ=="}}`
				Expect(compareEmbeddedDocuments(from, to, dyff.ParseEmbeddedDocuments(true))).To(Equal([]string{"/data/config.json/port"}))
			})

			It("should keep Secret.data keys without document extensions as text", func() {
				from := `{apiVersion: v1, kind: Secret, metadata: {name: x}, data: {"config.txt": "cG9ydDogODA4MA=="}}`
				to := `{apiVersion: v1, kind: Secret, metadata: {name: x}, data: {"config.txt": "cG9ydDogOTA5MA=="}}`
				Expect(compareEmbeddedDocuments(from, to, dyff.ParseEmbeddedDocuments(true))).To(Equal([]string{"/data/config.txt"}))
			})

			It("should not parse non-ConfigMaps in a sequence-root document", func() {
				from := `[{apiVersion: v1, kind: Pod, metadata: {name: x}, data: {"config.yaml": "port: 8080"}}]`
				to := `[{apiVersion: v1, kind: Pod, metadata: {name: x}, data: {"config.yaml": "port: 9090"}}]`
				paths := compareEmbeddedDocuments(from, to, dyff.ParseEmbeddedDocuments(true))
				Expect(paths).To(HaveLen(1))
				Expect(paths[0]).To(ContainSubstring("data/config.yaml"))
				Expect(paths[0]).ToNot(ContainSubstring("data/config.yaml/port"))
			})

			It("should resolve aliases to the owning ConfigMap without false matches", func() {
				from := "base: &cm {apiVersion: v1, kind: ConfigMap, metadata: {name: x}, data: {\"config.yaml\": \"port: 8080\"}}\nalias: *cm"
				to := "base: &cm {apiVersion: v1, kind: ConfigMap, metadata: {name: x}, data: {\"config.yaml\": \"port: 9090\"}}\nalias: *cm"
				Expect(compareEmbeddedDocuments(from, to, dyff.ParseEmbeddedDocuments(true))).To(ContainElement(ContainSubstring("data/config.yaml/port")))
			})

			It("should not match ConfigMap kinds in non-core API versions", func() {
				from := `{apiVersion: example.io/v1, kind: ConfigMap, metadata: {name: x}, data: {"config.yaml": "port: 8080"}}`
				to := `{apiVersion: example.io/v1, kind: ConfigMap, metadata: {name: x}, data: {"config.yaml": "port: 9090"}}`
				Expect(compareEmbeddedDocuments(from, to, dyff.ParseEmbeddedDocuments(true))).To(Equal([]string{"/data/config.yaml"}))
			})
		})

		Context("input files containing complex objects with custom keys", func() {
			It("cannot determine the keys through heuristics", func() {
				from, to, err := ytbx.LoadFiles(assets("issues", "issue-243", "to.yml"), assets("issues", "issue-243", "from.yml"))
				Expect(err).To(BeNil())
				Expect(from).ToNot(BeNil())
				Expect(to).ToNot(BeNil())

				results, err := dyff.CompareInputFiles(from, to, dyff.IgnoreOrderChanges(true))
				Expect(err).ToNot(HaveOccurred())
				Expect(results).ToNot(BeNil())
				Expect(results.Diffs).ToNot(HaveLen(0))
			})

			It("accurately reports no differences when keys are given", func() {
				from, to, err := ytbx.LoadFiles(assets("issues", "issue-243", "to.yml"), assets("issues", "issue-243", "from.yml"))
				Expect(err).To(BeNil())
				Expect(from).ToNot(BeNil())
				Expect(to).ToNot(BeNil())

				results, err := dyff.CompareInputFiles(from, to, dyff.IgnoreOrderChanges(true), dyff.AdditionalIdentifiers("branch"))
				Expect(err).NotTo(HaveOccurred())
				Expect(results).ToNot(BeNil())
				Expect(results.Diffs).To(HaveLen(0))
			})

			It("should produce deterministic results when lists with non-standard identifiers are compared", func() {
				from, to, err := ytbx.LoadFiles(assets("issues", "issue-525", "from.yaml"), assets("issues", "issue-525", "to.yaml"))
				Expect(err).To(BeNil())
				Expect(from).ToNot(BeNil())
				Expect(to).ToNot(BeNil())

				for range 100 {
					results, err := dyff.CompareInputFiles(from, to)
					Expect(err).NotTo(HaveOccurred())
					Expect(results).ToNot(BeNil())
					Expect(results.Diffs).To(HaveLen(4))
				}
			})
		})

		Context("when FormatStrings is enabled", func() {
			It("should report no differences when comparing identical named-entry lists", func() {
				doc := yml(`
spec:
  items:
  - id: "1"
  - id: "2"
`)
				results, err := compare(doc, doc, dyff.FormatStrings(true))
				Expect(err).ToNot(HaveOccurred())
				Expect(results).To(BeEmpty())
			})
		})
	})
})
