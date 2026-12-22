package support

import (
	"net/url"
	"regexp"

	"github.com/MustardSeedNetworks/roots/pkg/redact"
)

// WebhookSecrets returns the parts of an alert webhook URL to scrub from free
// text: its path and query are the receiver's credential, and so is a password
// in the address.
func WebhookSecrets(webhookURL string) []string {
	if webhookURL == "" {
		return nil
	}
	secrets := []string{webhookURL}
	parsed, err := url.Parse(webhookURL)
	if err != nil {
		return secrets
	}
	if password, set := parsed.User.Password(); set {
		secrets = append(secrets, password)
	}
	if user := parsed.User.Username(); user != "" {
		secrets = append(secrets, user)
	}
	if uri := parsed.RequestURI(); len(uri) > 1 {
		secrets = append(secrets, uri)
	}
	parsed.User, parsed.Fragment = nil, ""

	return append(secrets, parsed.String())
}

// webhookLogLine matches the rest of a webhook log line from its first URL on.
// Releases before the webhook log lines named only the host wrote the whole
// address into the error.
var webhookLogLine = regexp.MustCompile(`(?im)(webhook[^\n]*?\bhttps?://)(?:[^\s/?#"\\]*@)?([^\s/?#"\\@]*)[^\n]*`)

// scrubWebhookLog keeps the host in each webhook log line and drops what
// follows it, whichever webhook was configured when the line was written.
func scrubWebhookLog(text string) string {
	return webhookLogLine.ReplaceAllString(text, "${1}${2}/"+redact.Placeholder)
}
