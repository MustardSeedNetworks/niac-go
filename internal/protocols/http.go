package protocols

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

// HTTP content types.
const (
	contentTypeHTML = "text/html"
	contentTypeJSON = "application/json"
)

// HTTP status codes.
const (
	httpStatusOK                  = 200
	httpStatusCreated             = 201
	httpStatusNoContent           = 204
	httpStatusMovedPermanently    = 301
	httpStatusFound               = 302
	httpStatusNotModified         = 304
	httpStatusBadRequest          = 400
	httpStatusUnauthorized        = 401
	httpStatusForbidden           = 403
	httpStatusNotFound            = 404
	httpStatusInternalServerError = 500
	httpStatusNotImplemented      = 501
	httpStatusServiceUnavailable  = 503
)

// HTTPHandler handles HTTP requests and responses.
type HTTPHandler struct {
	stack *Stack
}

// NewHTTPHandler creates a new HTTP handler.
func NewHTTPHandler(stack *Stack) *HTTPHandler {
	return &HTTPHandler{
		stack: stack,
	}
}

// HTTPRequest is what a page depends on: the method, the path, and the target
// with its query as the client sent it.
type HTTPRequest struct {
	Method, Path, Target string
	ContentType          string
	Body                 []byte
}

// findCustomEndpoint finds the endpoint of a request: one for its exact target,
// query included, or else one for its path.
func findCustomEndpoint(device *config.Device, request *HTTPRequest) *config.HTTPEndpoint {
	if device == nil || device.HTTPConfig == nil {
		return nil
	}

	for _, path := range []string{request.Target, request.Path} {
		for i := range device.HTTPConfig.Endpoints {
			if ep := &device.HTTPConfig.Endpoints[i]; ep.Path == path && answersMethod(ep, request.Method) {
				return ep
			}
		}
	}

	return nil
}

// answersMethod reports whether an endpoint, which is for GET if it names no
// method, answers a request. HEAD asks for the headers of GET.
func answersMethod(endpoint *config.HTTPEndpoint, method string) bool {
	switch endpoint.Method {
	case "", http.MethodGet:
		return method == http.MethodGet || method == http.MethodHead
	default:
		return endpoint.Method == method
	}
}

// httpDeviceInfo contains device info for HTTP response generation.
type httpDeviceInfo struct {
	name       string
	deviceType string
	serverName string
	device     *config.Device
}

// getHTTPDeviceInfo extracts device info for response generation.
func getHTTPDeviceInfo(devices []*config.Device) httpDeviceInfo {
	info := httpDeviceInfo{
		name:       "Unknown",
		deviceType: "device",
		serverName: config.SimulatorName,
	}

	if len(devices) > 0 {
		info.device = devices[0]
		info.name = info.device.Name
		info.deviceType = info.device.Type
		if info.device.HTTPConfig != nil && info.device.HTTPConfig.ServerName != "" {
			info.serverName = info.device.HTTPConfig.ServerName
		}
	}

	return info
}

// generateDefaultBody generates the body for default HTTP endpoints.
func (h *HTTPHandler) generateDefaultBody(path string, info httpDeviceInfo) (string, int, string) {
	switch path {
	case "/", "/index.html":
		return fmt.Sprintf(`<!DOCTYPE html>
<html>
<head><title>%s - NIAC-Go</title></head>
<body>
<h1>%s</h1>
<p>Type: %s</p>
<p>Simulated by NIAC-Go</p>
<hr>
<small>Network In A Can - Go Edition</small>
</body>
</html>`, info.name, info.name, info.deviceType), httpStatusOK, contentTypeHTML

	case "/status":
		stats := h.stack.GetStats()
		return fmt.Sprintf(`<!DOCTYPE html>
<html>
<head><title>Status - %s</title></head>
<body>
<h1>Device Status</h1>
<p>Name: %s</p>
<p>Type: %s</p>
<h2>Statistics</h2>
<ul>
<li>Packets Received: %d</li>
<li>Packets Sent: %d</li>
<li>ARP Requests: %d</li>
<li>ICMP Requests: %d</li>
</ul>
</body>
</html>`, info.name, info.name, info.deviceType,
			stats.PacketsReceived, stats.PacketsSent,
			stats.ARPRequests, stats.ICMPRequests), httpStatusOK, contentTypeHTML

	case "/api/info":
		infoMap := map[string]string{
			"name":   info.name,
			"type":   info.deviceType,
			"server": config.SimulatorName,
			"status": "running",
		}
		jsonBytes, err := json.Marshal(infoMap)
		if err != nil {
			return `{"error":"internal"}`, httpStatusInternalServerError, contentTypeJSON
		}
		return string(jsonBytes), httpStatusOK, contentTypeJSON

	default:
		return notFoundPage(path, info), httpStatusNotFound, contentTypeHTML
	}
}

func notFoundPage(path string, info httpDeviceInfo) string {
	return fmt.Sprintf(`<!DOCTYPE html>
<html>
<head><title>404 Not Found</title></head>
<body>
<h1>404 Not Found</h1>
<p>The requested URL %s was not found on this server.</p>
<hr>
<small>%s - NIAC-Go</small>
</body>
</html>`, html.EscapeString(path), html.EscapeString(info.name))
}

// buildHTTPResponse constructs the final HTTP response bytes.
func buildHTTPResponse(statusCode int, serverName, contentType, body string) []byte {
	var response strings.Builder

	statusText := getStatusText(statusCode)
	fmt.Fprintf(&response, "HTTP/1.1 %d %s\r\n", statusCode, statusText)
	fmt.Fprintf(&response, "Date: %s\r\n", time.Now().UTC().Format(http.TimeFormat))
	fmt.Fprintf(&response, "Server: %s\r\n", serverName)
	fmt.Fprintf(&response, "Content-Type: %s\r\n", contentType)
	fmt.Fprintf(&response, "Content-Length: %d\r\n", len(body))
	response.WriteString("Connection: close\r\n")
	response.WriteString("\r\n")
	response.WriteString(body)

	return []byte(response.String())
}

// getStatusText returns HTTP status text for a status code.
func getStatusText(code int) string {
	switch code {
	case httpStatusOK:
		return "OK"
	case httpStatusCreated:
		return "Created"
	case httpStatusNoContent:
		return "No Content"
	case httpStatusMovedPermanently:
		return "Moved Permanently"
	case httpStatusFound:
		return "Found"
	case httpStatusNotModified:
		return "Not Modified"
	case httpStatusBadRequest:
		return "Bad Request"
	case httpStatusUnauthorized:
		return "Unauthorized"
	case httpStatusForbidden:
		return "Forbidden"
	case httpStatusNotFound:
		return "Not Found"
	case httpStatusInternalServerError:
		return "Internal Server Error"
	case httpStatusNotImplemented:
		return "Not Implemented"
	case httpStatusServiceUnavailable:
		return "Service Unavailable"
	default:
		return "Unknown"
	}
}

// getDeviceNames returns comma-separated device names.
func getDeviceNames(devices []*config.Device) string {
	if len(devices) == 0 {
		return "unknown"
	}

	names := make([]string, len(devices))
	for i, d := range devices {
		names[i] = d.Name
	}

	return strings.Join(names, ", ")
}
