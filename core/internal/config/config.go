package config

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"assistant/internal/identity"
)

type Config struct {
	Port          int
	DatabaseURL   string
	Access        identity.Access
	ShutdownDrain time.Duration
}

var serviceName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)

func Load(get func(string) string) (Config, error) {
	var problems []error
	fail := func(key, message string) {
		problems = append(problems, fmt.Errorf("%s %s", key, message))
	}

	config := Config{Port: 9200, DatabaseURL: get("ASSISTANT_DATABASE_URL")}
	if text := get("PORT"); text != "" {
		port, err := strconv.Atoi(text)
		if err != nil || port < 1 || port > 65535 {
			fail("PORT", "must be a port number")
		}
		config.Port = port
	}
	if address, err := url.Parse(config.DatabaseURL); err != nil || !strings.HasPrefix(address.Scheme, "postgres") {
		fail("ASSISTANT_DATABASE_URL", "must be a postgresql:// address")
	}
	if text := get("ASSISTANT_SHUTDOWN_DRAIN_SECONDS"); text != "" {
		seconds, err := strconv.Atoi(text)
		if err != nil || seconds < 0 || seconds > 60 {
			fail("ASSISTANT_SHUTDOWN_DRAIN_SECONDS", "must be between 0 and 60")
		}
		config.ShutdownDrain = time.Duration(seconds) * time.Second
	}

	for _, entry := range entries(get("ASSISTANT_OWNERS")) {
		parts := strings.Split(entry, "|")
		if len(parts) != 3 || !validIssuer(parts[0]) || parts[1] == "" || parts[2] == "" {
			fail("ASSISTANT_OWNERS", "must list issuer|client|subject, separated by commas")
			continue
		}
		config.Access.Owners = append(config.Access.Owners, identity.Principal{
			Issuer: parts[0], ClientID: parts[1], Subject: parts[2],
		})
	}
	if len(config.Access.Owners) == 0 {
		fail("ASSISTANT_OWNERS", "must have at least one account")
	}

	config.Access.Services = map[string]identity.ServiceClient{}
	for _, entry := range entries(get("ASSISTANT_SERVICES")) {
		name, client, found := strings.Cut(entry, "=")
		parts := strings.Split(client, "|")
		if !found || !serviceName.MatchString(name) || len(parts) != 2 || !validIssuer(parts[0]) || parts[1] == "" {
			fail("ASSISTANT_SERVICES", "must list name=issuer|client, separated by commas")
			continue
		}
		if _, repeated := config.Access.Services[name]; repeated {
			fail("ASSISTANT_SERVICES", "has "+name+" twice")
		}
		config.Access.Services[name] = identity.ServiceClient{Issuer: parts[0], ClientID: parts[1]}
	}
	if err := config.Access.Check(); err != nil {
		problems = append(problems, err)
	}
	return config, errors.Join(problems...)
}

func entries(text string) []string {
	var found []string
	for entry := range strings.SplitSeq(text, ",") {
		if entry = strings.TrimSpace(entry); entry != "" {
			found = append(found, entry)
		}
	}
	return found
}

func validIssuer(text string) bool {
	address, err := url.Parse(text)
	return err == nil && (address.Scheme == "https" || address.Scheme == "http") &&
		address.Host != "" && !strings.HasSuffix(text, "/")
}
