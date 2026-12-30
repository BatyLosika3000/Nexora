package main

import (
	"golang.org/x/sys/windows/registry"
	"net/http"
	"net/url"
	"os"
)

func init() {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = func(r *http.Request) (*url.URL, error) {
		// Honour an explicitly configured environment, including NO_PROXY.
		for _, name := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "NO_PROXY", "no_proxy"} {
			if os.Getenv(name) != "" {
				return http.ProxyFromEnvironment(r)
			}
		}
		k, e := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Internet Settings`, registry.QUERY_VALUE)
		if e != nil {
			return nil, nil
		}
		defer k.Close()
		on, _, e := k.GetIntegerValue("ProxyEnable")
		if e != nil || on == 0 {
			return nil, nil
		}
		server, _, _ := k.GetStringValue("ProxyServer")
		bypass, _, _ := k.GetStringValue("ProxyOverride")
		return configuredUpdateProxy(server, bypass, r.URL.Hostname()), nil
	}
	gitClient.Transport = tr
}
