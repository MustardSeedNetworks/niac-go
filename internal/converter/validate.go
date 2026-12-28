package converter

import (
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/go-playground/validator/v10"

	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
)

// ErrConfigInvalid is returned when struct-tag validation rejects a Config.
// Use errors.Is(err, ErrConfigInvalid) to distinguish validator failures
// from the sentinel errors (ErrDeviceMissingMAC etc.) raised by the manual
// ValidateConfig pre-checks.
var ErrConfigInvalid = errors.New("config validation failed")

// configValidator is the package-level validator. Initialised once at
// package load; immutable thereafter (validator.Validate is goroutine-safe
// once registration is complete). Exempted from gochecknoglobals via
// .golangci.yml — same pattern as other registry singletons in the repo.
var configValidator = newConfigValidator()

func newConfigValidator() *validator.Validate {
	v := validator.New(validator.WithRequiredStructEnabled())

	// Use yaml struct-tag names in error namespaces so messages read
	// `devices[0].mac` instead of `Devices[0].MAC`.
	v.RegisterTagNameFunc(yamlFieldName)
	v.RegisterStructValidation(validateBehaviorFaultPayload, BehaviorFault{})
	v.RegisterStructValidation(validateAuthoredInterfaceFault, InterfaceFault{})
	v.RegisterStructValidation(validateDHCPv4Options, DhcpServer{})
	v.RegisterStructValidation(validateDHCPScope, DhcpScope{})

	return v
}

func yamlFieldName(field reflect.StructField) string {
	tag := field.Tag.Get("yaml")
	if tag == "" || tag == "-" {
		return ""
	}
	name, _, _ := strings.Cut(tag, ",")
	return name
}

// ValidateStp checks one spanning-tree block as loading a document does.
func ValidateStp(stp *StpConfig) error {
	return validateConfigStruct(stp)
}

// InvalidError is an [ErrConfigInvalid] with what each rule of the struct tags found.
type InvalidError struct {
	Findings []apierr.Detail
}

func (e *InvalidError) Error() string {
	var text strings.Builder
	text.WriteString(ErrConfigInvalid.Error() + ":")
	for _, finding := range e.Findings {
		text.WriteString("\n  - " + finding.Field + ": " + finding.Reason)
	}
	return text.String()
}

func (e *InvalidError) Unwrap() error { return ErrConfigInvalid }

func validateConfigStruct(block any) error {
	err := configValidator.Struct(block)
	if err == nil {
		return nil
	}
	refused, ok := errors.AsType[validator.ValidationErrors](err)
	if !ok {
		return fmt.Errorf("%w: %w", ErrConfigInvalid, err)
	}
	invalid := &InvalidError{Findings: make([]apierr.Detail, 0, len(refused))}
	for _, rule := range refused {
		invalid.Findings = append(invalid.Findings, findingOf(rule))
	}
	return invalid
}

// findingOf is what one rule found, about the setting's path without the type that
// was checked.
func findingOf(rule validator.FieldError) apierr.Detail {
	_, field, _ := strings.Cut(rule.Namespace(), ".")
	value := fmt.Sprint(rule.Value())
	if text, isText := rule.Value().(string); isText {
		value = strconv.Quote(text)
	}
	switch rule.Tag() {
	case "required":
		return i18n.FoundRequired.At(field, nil)
	case "ip", "ip_addr":
		return i18n.FoundNotIP.At(field, apierr.Values{"value": value})
	case "ipv4":
		return i18n.FoundValueNotIPv4.At(field, apierr.Values{"value": value})
	case "ipv4_mask":
		return i18n.FoundValueNotMask.At(field, apierr.Values{"value": value})
	case "cidr":
		return i18n.FoundValueNotPrefix.At(field, apierr.Values{"value": value, "example": "192.0.2.0/24"})
	case "cidrv6":
		return i18n.FoundValueNotPrefix.At(field, apierr.Values{"value": value, "example": "2001:db8::/64"})
	case "mac":
		return i18n.FoundValueNotMAC.At(field, apierr.Values{"value": value})
	case "dhcp_pool", "required_with":
		return i18n.FoundDHCPPoolInvalid.At(field, apierr.Values{"limit": MaxDHCPv4PoolSize})
	case "oneof":
		return i18n.FoundValueNotListed.At(field, apierr.Values{"value": value, "choices": rule.Param()})
	case "unique":
		return i18n.FoundEntryTwice.At(field, nil)
	case "excluded":
		return i18n.FoundFaultSettingUnused.At(field, nil)
	}
	return findingOfBound(rule, field, value)
}

// findingOfBound is what a limit found: of a number, or of how much a setting holds.
func findingOfBound(rule validator.FieldError, field, value string) apierr.Detail {
	switch rule.Tag() {
	case "gt":
		return i18n.FoundNotAboveZero.At(field, nil)
	case "gte":
		return i18n.FoundValueBelow.At(field, apierr.Values{"value": value, "min": rule.Param()})
	case "lte":
		return i18n.FoundValueAbove.At(field, apierr.Values{"value": value, "max": rule.Param()})
	case "max":
		if text, isText := rule.Value().(string); isText {
			return i18n.FoundTooManyCharacters.At(field,
				apierr.Values{"max": rule.Param(), "size": utf8.RuneCountInString(text)})
		}
		return i18n.FoundTooManyEntries.At(field,
			apierr.Values{"max": rule.Param(), "size": reflect.ValueOf(rule.Value()).Len()})
	}
	return i18n.FoundSettingInvalid.At(field, nil)
}
