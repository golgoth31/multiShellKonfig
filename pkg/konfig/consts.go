package konfig

import "time"

const (
	filePerm          = 0600
	defaultNamespace  = "default"
	lastNamespaceFile = "last-namespace"

	requestTimeout = 10 * time.Second
	// client-go runs the exec plugin inside the request, so the deadline must
	// leave time for a browser or MFA login.
	execRequestTimeout = 5 * time.Minute
)
