package yamlschema

import (
	"fmt"
	"strings"
	"time"
)

// ValidateNetwork checks for duplicate FQDN/protocol combinations and
// port conflicts across all functions.
func ValidateNetwork(root *Node) []Failure {
	functions := root.Get("functions")
	if functions == nil {
		return nil
	}

	var failures []Failure

	type bindKey struct {
		protocol string
		bind     string
	}
	seen := make(map[bindKey]string)

	type portKey struct {
		protocol string
		bind     string
		port     string
	}
	ports := make(map[portKey]string)

	tlsMethod := getTLSMethod(root)

	for _, item := range functions.Items {
		name := item.GetValue("name")
		ingress := item.Get("ingress")
		if ingress == nil {
			continue
		}

		if ingress.IsScalar() && string(ingress.Value) == "disabled" {
			continue
		}

		external := ingress.Get("external")
		if external == nil {
			continue
		}

		for _, rule := range external.Items {
			protocol := rule.GetValue("protocol")
			bind := rule.GetValue("bind")
			port := rule.GetValue("port")

			if protocol == "" || bind == "" {
				continue
			}

			if (protocol == "https" || protocol == "grpc") && isIPAddress(bind) {
				if tlsMethod != "manual" {
					failures = append(failures, Failure{
						Line:    rule.Line,
						Message: fmt.Sprintf("function %q: %s bind to IP %q requires tls method 'manual' (current: %q)", name, protocol, bind, tlsMethod),
					})
				}
			}

			// Validate idle_timeout for UDP rules if present.
			if protocol == "udp" {
				idleTimeout := rule.GetValue("idle_timeout")
				if idleTimeout != "" {
					if _, err := time.ParseDuration(idleTimeout); err != nil {
						failures = append(failures, Failure{
							Line:    rule.Line,
							Message: fmt.Sprintf("function %q: invalid idle_timeout %q: %v", name, idleTimeout, err),
						})
					}
				}
			}

			if protocol == "tcp" || protocol == "udp" {
				pk := portKey{protocol: protocol, bind: bind, port: port}
				if existing, ok := ports[pk]; ok {
					failures = append(failures, Failure{
						Line:    rule.Line,
						Message: fmt.Sprintf("port conflict: function %q and %q both use %s %s:%s", name, existing, protocol, bind, port),
					})
				} else {
					ports[pk] = name
				}

				if bind == "0.0.0.0" {
					for k, fn := range ports {
						if k.protocol == protocol && k.port == port && k.bind != "0.0.0.0" && fn != name {
							failures = append(failures, Failure{
								Line:    rule.Line,
								Message: fmt.Sprintf("port conflict: function %q binds 0.0.0.0:%s (%s) which conflicts with %q on %s:%s", name, port, protocol, fn, k.bind, port),
							})
						}
					}
				} else {
					wildcard := portKey{protocol: protocol, bind: "0.0.0.0", port: port}
					if fn, ok := ports[wildcard]; ok && fn != name {
						failures = append(failures, Failure{
							Line:    rule.Line,
							Message: fmt.Sprintf("port conflict: function %q binds %s:%s (%s) which conflicts with %q on 0.0.0.0:%s", name, bind, port, protocol, fn, port),
						})
					}
				}
			} else {
				bk := bindKey{protocol: protocol, bind: bind}
				if existing, ok := seen[bk]; ok {
					failures = append(failures, Failure{
						Line:    rule.Line,
						Message: fmt.Sprintf("duplicate bind: function %q and %q both use %s on %s", name, existing, protocol, bind),
					})
				} else {
					seen[bk] = name
				}
			}
		}
	}

	return failures
}

// getTLSMethod extracts the TLS method from the zombie-edge service
// configuration.
func getTLSMethod(root *Node) string {
	platform := root.Get("platform")
	if platform == nil {
		return ""
	}
	services := platform.Get("services")
	if services == nil {
		return ""
	}
	edge := services.Get("zombie-edge")
	if edge == nil {
		return ""
	}
	tls := edge.Get("tls")
	if tls == nil {
		return ""
	}
	return tls.GetValue("method")
}

// isIPAddress performs a simple check for whether s looks like an IP
// address (v4 or v6) rather than a domain name.
func isIPAddress(s string) bool {
	if s == "" {
		return false
	}
	if strings.Contains(s, ":") {
		return true
	}
	parts := strings.Split(s, ".")
	if len(parts) != 4 {
		return false
	}
	for _, p := range parts {
		if p == "" {
			return false
		}
		for _, c := range p {
			if c < '0' || c > '9' {
				return false
			}
		}
	}
	return true
}
