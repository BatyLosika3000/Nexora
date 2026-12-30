package main

import (
	"net/url"
	"path"
	"strings"
)

// Windows' ProxyServer uses either a single address or protocol-specific
// entries, separated by semicolons. HTTPS targets normally use HTTP CONNECT.
func configuredUpdateProxy(server, bypass, host string) *url.URL {
	host = strings.ToLower(host)
	for _, item := range strings.Split(strings.ToLower(bypass), ";") {
		item = strings.TrimSpace(item)
		if item == "<local>" && !strings.Contains(host, ".") {
			return nil
		}
		if ok, _ := path.Match(item, host); ok {
			return nil
		}
	}
	value := strings.TrimSpace(server)
	if strings.Contains(value, "=") {
		value = ""
		for _, item := range strings.Split(server, ";") {
			k, v, ok := strings.Cut(item, "=")
			if ok && strings.EqualFold(strings.TrimSpace(k), "https") {
				value = strings.TrimSpace(v)
				break
			}
		}
	}
	if value == "" {
		return nil
	}
	if !strings.Contains(value, "://") {
		value = "http://" + value
	}
	u, e := url.Parse(value)
	if e != nil || u.Hostname() == "" || u.User != nil || u.Path != "" && u.Path != "/" || u.RawQuery != "" || u.Fragment != "" {
		return nil
	}
	switch u.Scheme {
	case "http", "https", "socks5", "socks5h":
		return u
	}
	return nil
}
