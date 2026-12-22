package packetdecode

import (
	"bytes"
	"slices"

	"github.com/gopacket/gopacket/layers"
)

const (
	fieldSNMPCommunity = "snmp.community"
	maskByte           = '*'
	// minMaskedSecret is the shortest known value searched for in a frame. A
	// shorter one would match header bytes; as an SNMP community it is still
	// masked where the dissector finds it.
	minMaskedSecret = 3
)

// MaskFrame returns a copy of frame with its SNMP community, and every one of
// secrets it carries, overwritten in place. Lengths and offsets do not change,
// so the copy dissects like the original.
func MaskFrame(frame []byte, link layers.LinkType, secrets []string) []byte {
	return maskBytes(frame, dissect(frame, link).tree, secrets)
}

// MaskPreview is [MaskFrame] for a frame dissected earlier, of which raw is the
// beginning. It returns the masked bytes and tree.
func MaskPreview(raw []byte, tree []Node, secrets []string) ([]byte, []Node) {
	return maskBytes(raw, tree, secrets), maskTree(tree, secrets)
}

// MaskText overwrites every one of secrets in text.
func MaskText(text string, secrets []string) string {
	return string(maskBytes([]byte(text), nil, secrets))
}

func maskBytes(data []byte, tree []Node, secrets []string) []byte {
	masked := slices.Clone(data)
	maskCommunity(masked, tree)
	for _, secret := range secrets {
		if len(secret) < minMaskedSecret {
			continue
		}
		for rest := masked; ; {
			at := bytes.Index(rest, []byte(secret))
			if at < 0 {
				break
			}
			fill(rest[at : at+len(secret)])
			rest = rest[at+len(secret):]
		}
	}

	return masked
}

func maskCommunity(data []byte, tree []Node) {
	for _, node := range tree {
		if node.Field == fieldSNMPCommunity {
			start := min(node.Start, len(data))
			fill(data[start:max(start, min(node.End, len(data)))])
		}
		maskCommunity(data, node.Children)
	}
}

func maskTree(tree []Node, secrets []string) []Node {
	masked := slices.Clone(tree)
	for i := range masked {
		node := &masked[i]
		if node.Field == fieldSNMPCommunity {
			node.Value = string(bytes.Repeat([]byte{maskByte}, len(node.Value)))
			node.Label = "community: " + node.Value
		}
		node.Label = MaskText(node.Label, secrets)
		node.Value = MaskText(node.Value, secrets)
		node.Children = maskTree(node.Children, secrets)
	}

	return masked
}

func fill(data []byte) {
	for i := range data {
		data[i] = maskByte
	}
}
