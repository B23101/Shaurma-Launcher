// Package localhttp — помічники для HTTP-серверів, що слухають лише 127.0.0.1.
package localhttp

import "strconv"

// HostAllowed каже, чи заголовок Host вказує саме на цей локальний сервер.
func HostAllowed(host string, port int) bool {
	p := strconv.Itoa(port)
	return host == "127.0.0.1:"+p || host == "localhost:"+p
}
