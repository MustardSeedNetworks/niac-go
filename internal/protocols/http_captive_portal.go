package protocols

import (
	"bytes"
	"net/http"

	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
)

const (
	captivePortalPath = "/niac-portal"
	httpHeaderEnd     = "\r\n\r\n"
)

// generateResponse is the page for a request, and only its headers for HEAD.
func (h *HTTPHandler) generateResponse(request *HTTPRequest, port layers.TCPPort, devices []*config.Device) []byte {
	response := h.page(request, port, devices)
	if head, _, found := bytes.Cut(response, []byte(httpHeaderEnd)); found && request.Method == http.MethodHead {
		return append(head, httpHeaderEnd...)
	}
	return response
}

func (h *HTTPHandler) page(request *HTTPRequest, port layers.TCPPort, devices []*config.Device) []byte {
	info := getHTTPDeviceInfo(devices)
	// A portal cannot take over a TLS connection without a certificate error, so
	// it answers on port 80 alone.
	if port == TCPPortHTTP && h.stack.deviceFaultActive(info.device, devicestate.FaultCaptivePortal) {
		return captivePortalResponse(request)
	}
	customEndpoint := findCustomEndpoint(info.device, request)
	var body string
	var statusCode int
	var contentType string
	if customEndpoint != nil {
		statusCode = customEndpoint.StatusCode
		if statusCode == 0 {
			statusCode = httpStatusOK
		}
		contentType = customEndpoint.ContentType
		if contentType == "" {
			contentType = contentTypeHTML
		}
		body = customEndpoint.Body
	} else {
		body, statusCode, contentType = h.generateDefaultBody(request.Path, info)
	}
	return buildHTTPResponse(statusCode, info.serverName, contentType, body)
}

func captivePortalResponse(request *HTTPRequest) []byte {
	if request.Path != captivePortalPath {
		return []byte("HTTP/1.1 302 Found\r\nLocation: " + captivePortalPath +
			"\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
	}
	const body = "<!DOCTYPE html><html><head><title>Captive portal</title></head>" +
		"<body><h1>Captive portal</h1><p>This simulated network requires portal access.</p>" +
		"<p>No sign-in information is collected.</p></body></html>"
	return buildHTTPResponse(httpStatusOK, "NIAC", contentTypeHTML, body)
}
