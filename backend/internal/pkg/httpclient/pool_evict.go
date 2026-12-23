package httpclient

import "strings"

// EvictProxyClients removes clients cached for a short-lived proxy listener.
func EvictProxyClients(proxyURL string) {
	proxyURL = strings.TrimSpace(proxyURL)
	if proxyURL == "" {
		return
	}
	prefix := proxyURL + "|"
	sharedClients.Range(func(key, _ any) bool {
		if k, ok := key.(string); ok && strings.HasPrefix(k, prefix) {
			sharedClients.Delete(key)
		}
		return true
	})
}
