// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"encoding/json"
	"runtime"
	"strings"
)

// hostInterface is an interface name that this system's validation accepts.
func hostInterface() string {
	if runtime.GOOS == "windows" {
		return `\Device\NPF_Loopback`
	}
	return "eth0"
}

// startBody is a start or preflight request written with "interface":"eth0",
// with the name this system accepts.
func startBody(body string) *strings.Reader {
	name, err := json.Marshal(hostInterface())
	if err != nil {
		panic(err)
	}
	return strings.NewReader(strings.ReplaceAll(body, `"interface":"eth0"`, `"interface":`+string(name)))
}
