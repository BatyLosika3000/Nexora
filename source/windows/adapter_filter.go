package main

import "strings"

func physicalLAN(name, description string, kind uint32) bool {
	s := strings.ToLower(name + " " + description)
	return (kind == 6 || kind == 71) && transferAdapter(name, description, kind) && !strings.Contains(s, "direct") && !strings.Contains(s, "virtual")
}

// Exclude adapters known to be unrelated to a physical phone transfer.
// Wi-Fi Direct virtual adapters are intentional and must remain eligible.
func physicalWLAN(name, description string, kind uint32) bool {
	s := strings.ToLower(name + " " + description)
	return kind == 71 && transferAdapter(name, description, kind) && !strings.Contains(s, "direct") && !strings.Contains(s, "virtual")
}

func transferAdapter(name, description string, kind uint32) bool {
	s := strings.ToLower(name + " " + description)
	if strings.Contains(s, "wi-fi direct") || strings.Contains(s, "wifi direct") {
		return true
	}
	switch kind {
	case 23, 24, 131:
		return false
	}
	for _, marker := range []string{"vmware", "virtualbox", "vethernet", "hyper-v", "virtual ethernet", "wsl", "wintun", "wireguard", "tap-windows", "tailscale", "zerotier", "openvpn", "tun adapter", "npcap", "loopback", "bluetooth"} {
		if strings.Contains(s, marker) {
			return false
		}
	}
	return kind == 6 || kind == 71
}
