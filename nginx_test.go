// Copyright 2026 by Harald Albrecht
//
// Licensed under the Apache License, Version 2.0 (the "License"); you may not
// use this file except in compliance with the License. You may obtain a copy
// of the License at
//
//    http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS, WITHOUT
// WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied. See the
// License for the specific language governing permissions and limitations
// under the License.

package tiap

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/compose-spec/compose-go/v2/types"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("NginxConfig", func() {

	Context("loading", func() {

		It("loads an nginx configuration", func() {
			workingDir := GinkgoT().TempDir()
			nginxDir := filepath.Join(workingDir, "nginx")
			Expect(os.MkdirAll(nginxDir, 0755)).To(Succeed())
			data := []byte(`{
				"frontend": [{
					"name": "my-app",
					"protocol": "HTTP",
					"port": "8080",
					"headers": ""
				}],
				"backend": [{
					"name": "my-api",
					"protocol": "HTTP",
					"port": "8090",
					"headers": {"X-Forwarded-Proto": "$scheme"}
				}]
			}`)
			Expect(os.WriteFile(filepath.Join(nginxDir, "nginx.json"), data, 0644)).To(Succeed())

			config, err := LoadNginxConfig(workingDir)
			Expect(err).NotTo(HaveOccurred())
			Expect(config).To(HaveLen(2))
			Expect(config["frontend"]).To(HaveLen(1))
			Expect(config["frontend"][0].Name).To(Equal("my-app"))
			Expect(config["frontend"][0].Protocol).To(Equal("HTTP"))
			Expect(config["frontend"][0].Port).To(Equal("8080"))
			Expect(string(config["frontend"][0].Headers)).To(Equal(`""`))
			Expect(config["backend"]).To(HaveLen(1))
			Expect(config["backend"][0].Name).To(Equal("my-api"))
			Expect(config["backend"][0].Headers).To(MatchJSON(`{"X-Forwarded-Proto":"$scheme"}`))
		})

		It("supports multiple forwardings for a service", func() {
			workingDir := GinkgoT().TempDir()
			nginxDir := filepath.Join(workingDir, "nginx")
			Expect(os.MkdirAll(nginxDir, 0755)).To(Succeed())
			data := []byte(`{
				"frontend": [
					{"name": "app-one", "port": "8080"},
					{"name": "app-two", "port": "8081"}
				]
			}`)
			Expect(os.WriteFile(filepath.Join(nginxDir, "nginx.json"), data, 0644)).To(Succeed())

			config, err := LoadNginxConfig(workingDir)
			Expect(err).NotTo(HaveOccurred())
			Expect(config["frontend"]).To(HaveLen(2))
			Expect(config["frontend"][0].Name).To(Equal("app-one"))
			Expect(config["frontend"][1].Name).To(Equal("app-two"))
		})

		It("returns an empty configuration when nginx.json is missing", func() {
			config, err := LoadNginxConfig(GinkgoT().TempDir())
			Expect(err).NotTo(HaveOccurred())
			Expect(config).To(BeEmpty())
		})

		It("returns an error when nginx.json contains invalid JSON", func() {
			workingDir := GinkgoT().TempDir()
			nginxDir := filepath.Join(workingDir, "nginx")
			Expect(os.MkdirAll(nginxDir, 0755)).To(Succeed())
			Expect(os.WriteFile(filepath.Join(nginxDir, "nginx.json"), []byte(`{invalid}`), 0644)).To(Succeed())

			_, err := LoadNginxConfig(workingDir)
			Expect(err).To(MatchError(ContainSubstring("parsing")))
		})

	})

	Context("validation", func() {

		var project *types.Project

		BeforeEach(func() {
			project = &types.Project{
				Services: types.Services{
					"frontend": {},
					"backend":  {},
				},
			}
		})

		It("accepts services that exist in the Compose project", func() {
			config := NginxConfig{"frontend": {}, "backend": {}}
			Expect(config.Validate(project)).To(Succeed())
		})

		It("rejects services that do not exist in the Compose project", func() {
			config := NginxConfig{"frontend": {}, "missing": {}}
			Expect(config.Validate(project)).To(MatchError(
				"nginx configuration references unknown compose services: missing",
			))
		})

		It("reports all missing services in sorted order", func() {
			config := NginxConfig{
				"z-service": {},
				"frontend":  {},
				"a-service": {},
			}
			Expect(config.Validate(project)).To(MatchError(
				"nginx configuration references unknown compose services: a-service, z-service",
			))
		})

		It("accepts multiple forwardings for an existing service", func() {
			config := NginxConfig{
				"frontend": {
					{Name: "app-one", Port: "8080"},
					{Name: "app-two", Port: "8081"},
				},
			}
			Expect(config.Validate(project)).To(Succeed())
		})

		It("accepts an empty configuration without a Compose project", func() {
			Expect(NginxConfig{}.Validate(nil)).To(Succeed())
		})

		It("rejects a nil Compose project for a non-empty configuration", func() {
			config := NginxConfig{"frontend": {}}
			Expect(config.Validate(nil)).To(MatchError(
				"cannot validate nginx configuration without a compose project",
			))
		})

	})

	Context("JSON round-tripping", func() {

		It("preserves unknown properties", func() {
			original := []byte(`{
				"name": "my-app",
				"protocol": "HTTP",
				"port": "8080",
				"futureOption": {
					"enabled": true,
					"mode": "advanced"
				}
			}`)
			var frontend NginxFrontend
			Expect(json.Unmarshal(original, &frontend)).To(Succeed())
			Expect(frontend.Name).To(Equal("my-app"))
			Expect(frontend.Protocol).To(Equal("HTTP"))
			Expect(frontend.Port).To(Equal("8080"))
			Expect(frontend.Extra).To(HaveKey("futureOption"))

			encoded, err := json.Marshal(frontend)
			Expect(err).NotTo(HaveOccurred())
			Expect(encoded).To(MatchJSON(original))
		})

		It("preserves unknown properties when nested in NginxConfig", func() {
			original := []byte(`{
				"frontend": [{
					"name": "my-app",
					"port": "8080",
					"futureOption": {"enabled": true}
				}]
			}`)
			var config NginxConfig
			Expect(json.Unmarshal(original, &config)).To(Succeed())

			encoded, err := json.Marshal(config)
			Expect(err).NotTo(HaveOccurred())
			Expect(encoded).To(MatchJSON(original))
		})

		It("preserves unknown properties when known properties are modified", func() {
			original := []byte(`{
				"name": "my-app",
				"port": "8080",
				"futureOption": {"enabled": true}
			}`)
			var frontend NginxFrontend
			Expect(json.Unmarshal(original, &frontend)).To(Succeed())
			frontend.Port = "9090"

			encoded, err := json.Marshal(frontend)
			Expect(err).NotTo(HaveOccurred())
			Expect(encoded).To(MatchJSON(`{
				"name": "my-app",
				"port": "9090",
				"futureOption": {"enabled": true}
			}`))
		})

		It("does not allow Extra to overwrite known properties", func() {
			frontend := NginxFrontend{
				Name: "original",
				Extra: map[string]json.RawMessage{
					"name":      json.RawMessage(`"overwritten"`),
					"newOption": json.RawMessage(`true`),
				},
			}
			encoded, err := json.Marshal(frontend)
			Expect(err).NotTo(HaveOccurred())
			Expect(encoded).To(MatchJSON(`{
				"name": "original",
				"newOption": true
			}`))
		})

		It("handles configurations without unknown properties", func() {
			var frontend NginxFrontend
			Expect(json.Unmarshal([]byte(`{"name":"my-app"}`), &frontend)).To(Succeed())
			Expect(frontend.Extra).To(BeNil())

			encoded, err := json.Marshal(frontend)
			Expect(err).NotTo(HaveOccurred())
			Expect(encoded).To(MatchJSON(`{"name":"my-app"}`))
		})

		It("preserves headers represented as either a string or an object", func() {
			for _, headers := range []string{
				`""`,
				`{"X-Forwarded-Proto":"$scheme"}`,
			} {
				frontend := NginxFrontend{Headers: json.RawMessage(headers)}
				encoded, err := json.Marshal(frontend)
				Expect(err).NotTo(HaveOccurred())

				var decoded NginxFrontend
				Expect(json.Unmarshal(encoded, &decoded)).To(Succeed())
				Expect(decoded.Headers).To(MatchJSON(headers))
			}
		})

	})

})
