package packetdecode

import (
	"bytes"
	"regexp"
	"slices"
	"strings"

	"github.com/gopacket/gopacket/layers"
)

const (
	fieldSNMPCommunity = "snmp.community"
	maskByte           = '*'
	ftpControlPort     = "21"
	// minMaskedSecret is the shortest known value searched for in a frame. A
	// shorter one would match header bytes; where a protocol carries it, it is
	// masked by its position.
	minMaskedSecret = 3
)

var (
	ftpPassword   = regexp.MustCompile(`(?i)\bPASS[ \t]+([^\r\n]+)`)
	authorization = regexp.MustCompile(`(?i)authorization:[ \t]*([^\r\n]+)`)
)

// MaskFrame returns a copy of frame without the credentials it carries: the
// fields that hold one or let a guess be tested (see maskSNMP, an FTP password,
// an HTTP Authorization header) and every one of secrets are overwritten. Lengths and
// offsets do not change, so the copy dissects like the original. Its transport
// checksum becomes zero, since the real one would confirm a guess.
func MaskFrame(frame []byte, link layers.LinkType, secrets []string) []byte {
	masked, _ := maskFrame(frame, dissect(frame, link).tree, secrets)

	return masked
}

// MaskPreview is [MaskFrame] for a frame dissected earlier, of which raw is the
// beginning. It returns the masked bytes and tree.
func MaskPreview(raw []byte, tree []Node, secrets []string) ([]byte, []Node) {
	masked, changed := maskFrame(raw, tree, secrets)

	return masked, maskTree(tree, secrets, changed || len(raw) == 0)
}

// MaskText overwrites the credentials in a line about a packet.
func MaskText(text string, secrets []string) string {
	data := []byte(text)
	maskMatches(data, ftpPassword)
	maskMatches(data, authorization)
	maskSecrets(data, secrets)

	return string(data)
}

func maskFrame(frame []byte, tree []Node, secrets []string) ([]byte, bool) {
	masked := slices.Clone(frame)
	onSNMPPort := slices.ContainsFunc(tree, func(node Node) bool { return node.Field == "snmp" })
	for _, start := range udpPayloads(tree) {
		maskSNMP(masked, start, onSNMPPort)
	}
	// A preview is cut short, but its tree was read from the whole frame.
	fillNodes(masked, tree, maskByte, func(node Node) bool { return node.Field == fieldSNMPCommunity })
	if usesPort(tree, ftpControlPort) {
		maskMatches(masked, ftpPassword)
	}
	maskMatches(masked, authorization)
	maskSecrets(masked, secrets)

	changed := !bytes.Equal(masked, frame)
	if changed {
		fillNodes(masked, tree, 0, coversPayload)
	}

	return masked, changed
}

// coversPayload reports a checksum computed over the bytes that were masked.
func coversPayload(node Node) bool {
	return strings.HasSuffix(node.Field, ".checksum") && node.Field != "ip.checksum"
}

func usesPort(tree []Node, port string) bool {
	return slices.ContainsFunc(tree, func(node Node) bool {
		return (node.Field == "tcp.srcport" || node.Field == "tcp.dstport") && node.Value == port ||
			usesPort(node.Children, port)
	})
}

func maskMatches(data []byte, pattern *regexp.Regexp) {
	for _, match := range pattern.FindAllSubmatchIndex(data, -1) {
		fill(data[match[2]:match[3]], maskByte)
	}
}

func maskSecrets(data []byte, secrets []string) {
	for _, secret := range secrets {
		if len(secret) < minMaskedSecret {
			continue
		}
		for rest := data; ; {
			at := bytes.Index(rest, []byte(secret))
			if at < 0 {
				break
			}
			fill(rest[at:at+len(secret)], maskByte)
			rest = rest[at+len(secret):]
		}
	}
}

// fillNodes overwrites the bytes of every node that match selects.
func fillNodes(data []byte, tree []Node, with byte, match func(Node) bool) {
	for _, node := range tree {
		if match(node) {
			start := min(node.Start, len(data))
			fill(data[start:max(start, min(node.End, len(data)))], with)
		}
		fillNodes(data, node.Children, with, match)
	}
}

func maskTree(tree []Node, secrets []string, changed bool) []Node {
	masked := slices.Clone(tree)
	for i := range masked {
		node := &masked[i]
		switch {
		case node.Field == fieldSNMPCommunity:
			node.Value = strings.Repeat(string(maskByte), len(node.Value))
			node.Label = "community: " + node.Value
		case changed && coversPayload(*node):
			node.Label, node.Value = "Checksum: not shown", ""
		default:
			node.Label = MaskText(node.Label, secrets)
			node.Value = MaskText(node.Value, secrets)
		}
		node.Children = maskTree(node.Children, secrets, changed)
	}

	return masked
}

func fill(data []byte, with byte) {
	for i := range data {
		data[i] = with
	}
}
