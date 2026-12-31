package manifest

// URL is where an exposed service is reached, empty without a domain.
func (e *ExposeSpec) URL() string {
	if e == nil || e.Domain == "" {
		return ""
	}
	if e.Protocol == ProtocolTCP {
		return e.Domain + ":443"
	}
	if e.TLS {
		return "https://" + e.Domain
	}
	return "http://" + e.Domain
}
