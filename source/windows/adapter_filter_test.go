package main

import "testing"

func TestTransferAdapter(t *testing.T) {
	for _, c := range []struct {
		name, desc string
		kind       uint32
		want       bool
	}{
		{"Беспроводная сеть", "MediaTek Wi-Fi 6", 71, true},
		{"Подключение по локальной сети* 8", "Microsoft Wi-Fi Direct Virtual Adapter", 6, true},
		{"VMware Network Adapter VMnet8", "VMware Virtual Ethernet Adapter", 6, false},
		{"vEthernet (Default Switch)", "Hyper-V Virtual Ethernet Adapter", 6, false},
		{"VPN", "Wintun Userspace Tunnel", 6, false},
		{"Ethernet", "Realtek PCIe GbE", 6, true},
		{"Network", "Bluetooth Device", 6, false},
		{"Tunnel", "Tunnel", 131, false},
	} {
		if got := transferAdapter(c.name, c.desc, c.kind); got != c.want {
			t.Errorf("%+v => %v", c, got)
		}
	}
}
