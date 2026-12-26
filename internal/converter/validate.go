package converter

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/go-playground/validator/v10"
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

func validateConfigStruct(block any) error {
	err := configValidator.Struct(block)
	if err == nil {
		return nil
	}
	var verrs validator.ValidationErrors
	if !errors.As(err, &verrs) {
		return fmt.Errorf("%w: %w", ErrConfigInvalid, err)
	}
	msgs := make([]string, 0, len(verrs))
	for _, fe := range verrs {
		msgs = append(msgs, formatFieldError(fe))
	}
	return fmt.Errorf("%w:\n  - %s", ErrConfigInvalid, strings.Join(msgs, "\n  - "))
}

func formatFieldError(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return fmt.Sprintf("%s is required", fe.Namespace())
	case "ip":
		return fmt.Sprintf("%s: %q is not a valid IP address", fe.Namespace(), fe.Value())
	case "ipv4":
		return fmt.Sprintf("%s: %q is not a valid IPv4 address", fe.Namespace(), fe.Value())
	case "ipv4_mask":
		return fmt.Sprintf("%s: %q is not a contiguous IPv4 subnet mask", fe.Namespace(), fe.Value())
	case "dhcp_pool":
		return fmt.Sprintf(
			"%s: pool endpoints must be paired IPv4 addresses in ascending order with at most %d addresses",
			fe.Namespace(),
			MaxDHCPv4PoolSize,
		)
	case "mac":
		return fmt.Sprintf("%s: %q is not a valid MAC address", fe.Namespace(), fe.Value())
	case "oneof":
		if _, text := fe.Value().(string); !text {
			return fmt.Sprintf("%s: %v is not one of [%s]", fe.Namespace(), fe.Value(), fe.Param())
		}
		return fmt.Sprintf("%s: %q is not one of [%s]", fe.Namespace(), fe.Value(), fe.Param())
	case "gte", "lte", "gt", "lt":
		return fmt.Sprintf("%s: %v fails rule %s=%s", fe.Namespace(), fe.Value(), fe.Tag(), fe.Param())
	case "max", "min":
		// A list cap is something an operator can act on, so say the limit and
		// what they supplied rather than naming the rule that caught it.
		return fmt.Sprintf("%s: %s %s entries, got %d",
			fe.Namespace(), boundWord(fe.Tag()), fe.Param(), lengthOf(fe.Value()))
	default:
		return fmt.Sprintf("%s: failed rule %q", fe.Namespace(), fe.Tag())
	}
}

func boundWord(tag string) string {
	if tag == "min" {
		return "at least"
	}

	return "at most"
}

// lengthOf reports the size of the value a length rule rejected, which for the
// list and string rules this formatter serves is what the operator supplied.
func lengthOf(value any) int {
	rv := reflect.ValueOf(value)
	if kind := rv.Kind(); kind == reflect.Slice || kind == reflect.Array ||
		kind == reflect.Map || kind == reflect.String {
		return rv.Len()
	}

	return 0
}
