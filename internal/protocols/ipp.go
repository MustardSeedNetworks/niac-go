package protocols

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

// A printer's IPP port answers the one question discovery tools ask, what the
// printer is (Get-Printer-Attributes, RFC 8011 section 4.2.5). It takes no jobs.
const (
	ippContentType = "application/ipp"
	ippPath        = "/ipp/print"

	ippHeaderSize   = 8
	ippGetPrinter   = 0x000B
	ippMaxVersion   = 2
	ippMaxAttribute = 1023 // the longest keyword, name or URI (RFC 8011 section 5.1)

	ippOK                  = 0x0000
	ippBadRequest          = 0x0400
	ippNotFound            = 0x0406
	ippOperationNotHandled = 0x0501
	ippVersionNotHandled   = 0x0503

	ippOperationGroup = 0x01
	ippPrinterGroup   = 0x04
	ippEndOfGroups    = 0x03
	ippFirstValueTag  = 0x10

	ippBoolean  = 0x22
	ippInteger  = 0x21
	ippEnum     = 0x23
	ippText     = 0x41
	ippName     = 0x42
	ippKeyword  = 0x44
	ippURI      = 0x45
	ippCharset  = 0x47
	ippLanguage = 0x48
	ippMimeType = 0x49

	ippPrinterIdle = 3
)

type ippAttribute struct {
	tag    byte
	name   string
	values []string
}

// ippInt is an integer, enum or boolean of an attribute as it goes on the wire.
func ippInt(value uint32) string { return string(binary.BigEndian.AppendUint32(nil, value)) }

// ippAnswer answers one IPP request to device, which the client reached at
// server.
func ippAnswer(request []byte, path string, device *config.Device, server net.Addr, uptime uint32) []byte {
	if len(request) < ippHeaderSize {
		return ippResponse(make([]byte, ippHeaderSize), ippBadRequest, nil)
	}
	asked, err := ippAttributes(request[ippHeaderSize:])
	operation := binary.BigEndian.Uint16(request[2:])
	switch {
	case request[0] == 0 || request[0] > ippMaxVersion:
		header := append([]byte{ippMaxVersion, 0, 0, 0}, request[4:ippHeaderSize]...)
		return ippResponse(header, ippVersionNotHandled, nil)
	case err != nil || !ippNamesCharsetFirst(asked):
		return ippResponse(request, ippBadRequest, nil)
	case path != ippPath && path != "/":
		return ippResponse(request, ippNotFound, nil)
	case operation != ippGetPrinter:
		return ippResponse(request, ippOperationNotHandled, nil)
	}
	return ippResponse(request, ippOK, ippRequested(asked, ippPrinterAttributes(device, server, uptime)))
}

// ippNamesCharsetFirst reports whether a request begins with its charset and
// language, as RFC 8011 section 4.1.4 demands.
func ippNamesCharsetFirst(attributes []ippAttribute) bool {
	return len(attributes) > 1 && attributes[0].tag == ippCharset && attributes[0].name == "attributes-charset" &&
		attributes[1].tag == ippLanguage && attributes[1].name == "attributes-natural-language"
}

// ippRequested leaves only the attributes the client asked for. A client that
// names none, or a group of them, gets all.
func ippRequested(asked, attributes []ippAttribute) []ippAttribute {
	index := slices.IndexFunc(asked, func(a ippAttribute) bool { return a.name == "requested-attributes" })
	if index < 0 {
		return attributes
	}
	names := asked[index].values
	if slices.Contains(names, "all") || slices.Contains(names, "printer-description") {
		return attributes
	}
	return slices.DeleteFunc(attributes, func(a ippAttribute) bool { return !slices.Contains(names, a.name) })
}

func ippPrinterAttributes(device *config.Device, server net.Addr, uptime uint32) []ippAttribute {
	return []ippAttribute{
		{ippURI, "printer-uri-supported", []string{"ipp://" + server.String() + ippPath}},
		{ippKeyword, "uri-authentication-supported", []string{"none"}},
		{ippKeyword, "uri-security-supported", []string{"none"}},
		{ippName, "printer-name", []string{ippClip(device.Name)}},
		{ippText, "printer-info", []string{ippClip(device.Name)}},
		{ippText, "printer-location", []string{ippClip(device.SNMPConfig.SysLocation)}},
		{ippText, "printer-make-and-model", []string{ippClip(printerModel(device))}},
		{ippEnum, "printer-state", []string{ippInt(ippPrinterIdle)}},
		{ippKeyword, "printer-state-reasons", []string{"none"}},
		{ippBoolean, "printer-is-accepting-jobs", []string{"\x00"}},
		{ippInteger, "queued-job-count", []string{ippInt(0)}},
		{ippInteger, "printer-up-time", []string{ippInt(max(uptime, 1))}},
		{ippKeyword, "ipp-versions-supported", []string{"1.0", "1.1", "2.0"}},
		{ippEnum, "operations-supported", []string{ippInt(ippGetPrinter)}},
		{ippCharset, "charset-configured", []string{"utf-8"}},
		{ippCharset, "charset-supported", []string{"utf-8"}},
		{ippLanguage, "natural-language-configured", []string{"en"}},
		{ippLanguage, "generated-natural-language-supported", []string{"en"}},
		{ippMimeType, "document-format-default", []string{"application/octet-stream"}},
		{ippMimeType, "document-format-supported", []string{"application/octet-stream"}},
		{ippKeyword, "pdl-override-supported", []string{"not-attempted"}},
		{ippKeyword, "compression-supported", []string{"none"}},
	}
}

// printerModel is the model the device already gives over PJL or SNMP.
func printerModel(device *config.Device) string {
	if device.JetDirectConfig != nil && device.JetDirectConfig.PJLID != "" {
		return device.JetDirectConfig.PJLID
	}
	if device.SNMPConfig.SysDescr != "" {
		return device.SNMPConfig.SysDescr
	}
	return device.Name
}

// ippClip keeps a text within the 127 octets RFC 8011 allows for it.
func ippClip(text string) string {
	const limit = 127
	return strings.ToValidUTF8(text[:min(len(text), limit)], "")
}

func ippResponse(request []byte, status uint16, printer []ippAttribute) []byte {
	response := append([]byte{}, request[:ippHeaderSize]...)
	binary.BigEndian.PutUint16(response[2:], status)
	response = ippAppend(append(response, ippOperationGroup), []ippAttribute{
		{ippCharset, "attributes-charset", []string{"utf-8"}},
		{ippLanguage, "attributes-natural-language", []string{"en"}},
	})
	if len(printer) > 0 {
		response = ippAppend(append(response, ippPrinterGroup), printer)
	}
	return append(response, ippEndOfGroups)
}

func ippAppend(data []byte, attributes []ippAttribute) []byte {
	for _, attribute := range attributes {
		name := attribute.name
		for _, value := range attribute.values {
			data = append(data, attribute.tag)
			data = append(binary.BigEndian.AppendUint16(data, safeconv.Uint16(len(name))), name...)
			data = append(binary.BigEndian.AppendUint16(data, safeconv.Uint16(len(value))), value...)
			name = "" // a further value of the same attribute
		}
	}
	return data
}

// ippAttributes reads the operation attributes of a request (RFC 8010 section
// 3.1). Other groups and a document after them are not read.
func ippAttributes(data []byte) ([]ippAttribute, error) {
	if len(data) == 0 || data[0] != ippOperationGroup {
		return nil, errors.New("the operation attributes are missing")
	}
	var attributes []ippAttribute
	for data = data[1:]; len(data) > 0; {
		tag := data[0]
		if tag < ippFirstValueTag {
			return attributes, nil
		}
		name, rest, err := ippField(data[1:])
		if err != nil {
			return nil, err
		}
		var value string
		if value, data, err = ippField(rest); err != nil {
			return nil, err
		}
		switch {
		case name != "":
			attributes = append(attributes, ippAttribute{tag, name, []string{value}})
		case len(attributes) == 0:
			return nil, errors.New("a value without an attribute")
		default:
			last := &attributes[len(attributes)-1]
			last.values = append(last.values, value)
		}
	}
	return nil, errors.New("the attributes have no end")
}

func ippField(data []byte) (string, []byte, error) {
	const lengthSize = 2
	if len(data) < lengthSize {
		return "", nil, errors.New("a length is cut off")
	}
	size := int(binary.BigEndian.Uint16(data))
	if data = data[lengthSize:]; size > len(data) || size > ippMaxAttribute {
		return "", nil, fmt.Errorf("a field of %d octets", size)
	}
	return string(data[:size]), data[size:], nil
}
