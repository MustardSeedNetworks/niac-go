package packetdecode

// Node is one line of the dissection tree: what Wireshark's packet-details
// pane shows for a frame. A protocol layer is a Node whose Field is the
// protocol's filter name ("udp") and whose children are its fields.
//
// Field and Value are what the browser's display filter matches and what
// "Apply as Filter" writes, so Field uses Wireshark's display-filter names
// (eth.src, ip.ttl, udp.dstport, snmp.name, lldp.chassis.id.mac) and Value is
// the bare comparable value ("161", "02:00:00:00:00:01"), not the label text.
//
// Start and End are byte offsets into the frame, End exclusive; selecting the
// line highlights those bytes in the hex pane. Start == End marks a value the
// dissector derived rather than read (Wireshark's bracketed fields).
type Node struct {
	Label    string `json:"label"`
	Field    string `json:"field,omitempty"`
	Value    string `json:"value,omitempty"`
	Start    int    `json:"start"`
	End      int    `json:"end"`
	Children []Node `json:"children,omitempty"`
}
