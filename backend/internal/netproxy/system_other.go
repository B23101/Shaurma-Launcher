//go:build !windows

package netproxy

import "net/url"

// systemProxy — на Linux і macOS системний проксі береться зі змінних середовища (http_proxy, https_proxy, no_proxy).
func systemProxy(*url.URL) (*url.URL, bool) { return nil, false }
