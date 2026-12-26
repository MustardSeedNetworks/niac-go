package capturetest

import "github.com/gopacket/gopacket/pcap"

func loadLibrary() error { return pcap.LoadWinPCAP() }
