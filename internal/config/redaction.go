package config

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/MustardSeedNetworks/roots/pkg/redact"
	"gopkg.in/yaml.v3"

	"github.com/MustardSeedNetworks/niac-go/internal/converter"
)

// ErrCredentialsRemoved reports a scenario copied from a view that left its
// credentials out. Saving it would replace the real ones with the placeholder.
var ErrCredentialsRemoved = errors.New("this copy was read without its credentials")

// Credentials returns every distinct credential value the scenario carries.
func (c *Config) Credentials() []string {
	var out []string
	c.eachDevice(func(device *Device) {
		device.eachCredential(func(value string) string {
			out = append(out, value)
			return value
		})
	})
	slices.Sort(out)

	return slices.Compact(out)
}

// WithoutCredentials returns a copy of the scenario with [redact.Placeholder]
// for every credential that is set. An unset one stays unset, so the copy never
// claims a credential exists where none does. The copy shares everything else
// with c.
func (c *Config) WithoutCredentials() *Config {
	if c == nil {
		return nil
	}
	copied := *c
	copied.Devices = slices.Clone(c.Devices)
	copied.Segments = slices.Clone(c.Segments)
	for i := range copied.Segments {
		copied.Segments[i].Devices = slices.Clone(copied.Segments[i].Devices)
	}
	copied.eachDevice(func(device *Device) {
		device.cloneCredentialHolders()
		device.eachCredential(func(string) string { return redact.Placeholder })
	})

	return &copied
}

// checkCredentialsPresent refuses a scenario in which a credential is the
// placeholder [Config.WithoutCredentials] and [TextWithoutCredentials] write.
func (c *Config) checkCredentialsPresent() error {
	var err error
	c.eachDevice(func(device *Device) {
		device.eachCredential(func(value string) string {
			if value == redact.Placeholder && err == nil {
				err = fmt.Errorf("%w: device %q has %s where a credential belongs",
					ErrCredentialsRemoved, device.Name, redact.Placeholder)
			}
			return value
		})
	})

	return err
}

func (c *Config) eachDevice(visit func(*Device)) {
	if c == nil {
		return
	}
	for i := range c.Devices {
		visit(&c.Devices[i])
	}
	for i := range c.Segments {
		for j := range c.Segments[i].Devices {
			visit(&c.Segments[i].Devices[j])
		}
	}
}

// eachCredential calls visit with every credential the device has set and
// stores what it returns. It is the one list of them: hiding, collecting and
// checking all go through it, and a new credential field is added here.
func (d *Device) eachCredential(visit func(value string) string) {
	field := func(value *string) {
		if *value == "" {
			return
		}
		// Only a change is written, since a running scenario is read by others.
		if next := visit(*value); next != *value {
			*value = next
		}
	}
	field(&d.SNMPConfig.Community)
	for i := range d.SNMPConfig.CommunityIncludes {
		field(&d.SNMPConfig.CommunityIncludes[i].Community)
	}
	if d.SNMPConfig.Traps != nil {
		field(&d.SNMPConfig.Traps.Community)
	}
	if d.SNMPv3Config != nil {
		for i := range d.SNMPv3Config.Users {
			field(&d.SNMPv3Config.Users[i].AuthPassword)
			field(&d.SNMPv3Config.Users[i].PrivPassword)
		}
	}
	if d.FTPConfig != nil {
		for i := range d.FTPConfig.Users {
			field(&d.FTPConfig.Users[i].Password)
		}
	}
	d.eachSignInCredential(field)
	for key, value := range d.Properties {
		if value == "" || !redact.Key(key) {
			continue
		}
		if next := visit(value); next != value {
			d.Properties[key] = next
		}
	}
}

// eachSignInCredential is the 802.1X and RADIUS part of eachCredential.
func (d *Device) eachSignInCredential(field func(value *string)) {
	if d.Dot1XConfig != nil {
		field(&d.Dot1XConfig.SharedSecret)
	}
	if d.RADIUSConfig != nil {
		for i := range d.RADIUSConfig.Clients {
			field(&d.RADIUSConfig.Clients[i].SharedSecret)
		}
		for i := range d.RADIUSConfig.Users {
			field(&d.RADIUSConfig.Users[i].Password)
		}
	}
}

// cloneCredentialHolders gives d its own copy of everything eachCredential
// reaches, so changing one leaves the device d was copied from alone.
func (d *Device) cloneCredentialHolders() {
	d.Properties = maps.Clone(d.Properties)
	d.SNMPConfig.CommunityIncludes = slices.Clone(d.SNMPConfig.CommunityIncludes)
	if d.SNMPConfig.Traps != nil {
		traps := *d.SNMPConfig.Traps
		d.SNMPConfig.Traps = &traps
	}
	if d.SNMPv3Config != nil {
		snmpv3 := *d.SNMPv3Config
		snmpv3.Users = slices.Clone(snmpv3.Users)
		d.SNMPv3Config = &snmpv3
	}
	if d.FTPConfig != nil {
		ftp := *d.FTPConfig
		ftp.Users = slices.Clone(ftp.Users)
		d.FTPConfig = &ftp
	}
	if d.Dot1XConfig != nil {
		dot1x := *d.Dot1XConfig
		d.Dot1XConfig = &dot1x
	}
	if d.RADIUSConfig != nil {
		radius := *d.RADIUSConfig
		radius.Clients = slices.Clone(radius.Clients)
		radius.Users = slices.Clone(radius.Users)
		d.RADIUSConfig = &radius
	}
}

// TextWithoutCredentials returns scenario YAML with [redact.Placeholder] for
// the value of every key that names a credential. The rest of the document
// keeps its order and spelling, except that comments go, since a comment can
// hold anything. Text that does not read as a scenario is an error: a
// credential in it can be under any key.
func TextWithoutCredentials(content string) (string, error) {
	if _, err := converter.ParseYAMLConfig([]byte(content)); err != nil {
		return "", fmt.Errorf("read the scenario to remove its credentials: %w", err)
	}

	return hideCredentialKeys(content)
}

func hideCredentialKeys(content string) (string, error) {
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(content), &document); err != nil {
		return "", fmt.Errorf("parse the scenario to remove its credentials: %w", err)
	}
	if document.IsZero() {
		return "", nil
	}
	removeCredentials(&document)

	var out bytes.Buffer
	encoder := yaml.NewEncoder(&out)
	encoder.SetIndent(yamlIndent)
	if err := encoder.Encode(&document); err != nil {
		return "", fmt.Errorf("write the scenario without its credentials: %w", err)
	}

	return out.String(), nil
}

// yamlIndent is the indentation the shipped scenarios use.
const yamlIndent = 2

func removeCredentials(node *yaml.Node) {
	node.HeadComment, node.LineComment, node.FootComment = "", "", ""
	for i, child := range node.Content {
		removeCredentials(child)
		if node.Kind == yaml.MappingNode && i%2 == 1 && redact.Key(node.Content[i-1].Value) {
			hideScalars(child)
		}
	}
}

// hideScalars replaces the value under a credential's key: the scalar itself,
// the anchor an alias names, or each scalar of a list.
func hideScalars(node *yaml.Node) {
	switch node.Kind {
	case yaml.AliasNode:
		hideScalars(node.Alias)
	case yaml.SequenceNode:
		for _, item := range node.Content {
			hideScalars(item)
		}
	case yaml.ScalarNode:
		if node.Value != "" {
			node.Value, node.Tag, node.Style = redact.Placeholder, "!!str", yaml.DoubleQuotedStyle
		}
	case yaml.DocumentNode, yaml.MappingNode:
	}
}
