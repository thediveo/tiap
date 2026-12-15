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
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/thediveo/nonstd/xslices"
)

// NginxConfig represents the Industrial Edge nginx.json configuration. The map
// keys identify the Compose services exposed through the reverse proxy. Note
// that each service can have multiple forwardings.
type NginxConfig map[string][]NginxFrontend

// NginxFrontend represents a reverse proxy configuration for a Compose service.
type NginxFrontend struct {
	Name                string          `json:"name,omitempty"`
	Protocol            string          `json:"protocol,omitempty"`
	Port                string          `json:"port,omitempty"`
	Headers             json.RawMessage `json:"headers,omitempty"`
	RewriteTarget       string          `json:"rewriteTarget,omitempty"`
	RewriteTargetLegacy string          `json:"rewritetarget,omitempty"`
	SubPath             string          `json:"subPath,omitempty"`
	IsSecureRedirection bool            `json:"isSecureRedirection,omitempty"`
	BypassURLDecoding   bool            `json:"bypassUrlDecoding,omitempty"`
	VHost               string          `json:"vHost,omitempty"`

	Extra map[string]json.RawMessage `json:"-"`
}

// LoadNginxConfig loads the nginx.json file from an application repository.
// Applications without an nginx.json file are supported.
func LoadNginxConfig(workingDir string) (NginxConfig, error) {
	filename := filepath.Join(workingDir, "nginx", "nginx.json")
	data, err := os.ReadFile(filename)
	if err != nil {
		if os.IsNotExist(err) {
			return NginxConfig{}, nil
		}
		return nil, fmt.Errorf("reading %s: %w", filename, err)
	}
	var config NginxConfig
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", filename, err)
	}
	return config, nil
}

// Validate checks that all services referenced by the NGINX configuration
// exist in the Compose project.
func (n NginxConfig) Validate(project *types.Project) error {
	if len(n) == 0 {
		return nil
	}
	if project == nil {
		return fmt.Errorf("cannot validate nginx configuration without a compose project")
	}
	missing := xslices.SortedCopy(
		xslices.Filter(
			slices.Collect(maps.Keys(n)),
			func(service string) bool {
				_, exists := project.Services[service]
				return !exists
			},
		),
	)
	if len(missing) == 0 {
		return nil
	}
	return fmt.Errorf(
		"nginx configuration references unknown compose services: %s",
		strings.Join(missing, ", "),
	)
}

// nginxKnownFields returns the JSON field names defined by NginxFrontend,
// excluding the Extra field used to preserve unknown properties.
func nginxKnownFields() map[string]struct{} {
	fields := make(map[string]struct{})
	t := reflect.TypeFor[NginxFrontend]()
	for _, field := range reflect.VisibleFields(t) {
		if field.Name == "Extra" {
			continue
		}
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name == "" {
			name = field.Name
		}
		fields[name] = struct{}{}
	}
	return fields
}

// UnmarshalJSON decodes known NGINX frontend properties and preserves
// unknown properties in Extra for lossless configuration round-tripping.
func (n *NginxFrontend) UnmarshalJSON(data []byte) error {
	type KnownFields NginxFrontend
	var known KnownFields
	if err := json.Unmarshal(data, &known); err != nil {
		return err
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(data, &all); err != nil {
		return err
	}
	*n = NginxFrontend(known)
	knownFields := nginxKnownFields()
	n.Extra = make(map[string]json.RawMessage)
	for key, value := range all {
		if _, ok := knownFields[key]; !ok {
			n.Extra[key] = value
		}
	}
	if len(n.Extra) == 0 {
		n.Extra = nil
	}
	return nil
}

// MarshalJSON encodes known NGINX frontend properties and merges preserved
// unknown properties from Extra without overwriting known properties.
func (n NginxFrontend) MarshalJSON() ([]byte, error) {
	type KnownFields NginxFrontend
	known, err := json.Marshal(KnownFields(n))
	if err != nil {
		return nil, err
	}
	var result map[string]json.RawMessage
	if err := json.Unmarshal(known, &result); err != nil {
		return nil, err
	}
	for key, value := range n.Extra {
		if _, exists := result[key]; !exists {
			result[key] = value
		}
	}
	return json.Marshal(result)
}
