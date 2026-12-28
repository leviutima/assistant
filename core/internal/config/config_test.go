package config

import (
	"strings"
	"testing"
	"time"
)

func environment(changes map[string]string) func(string) string {
	values := map[string]string{
		"ASSISTANT_DATABASE_URL": "postgresql://a:b@localhost/assistant",
		"ASSISTANT_OWNERS":       "https://id.example/realms/home|app|user-1, https://id.example/realms/master|console|user-2",
		"ASSISTANT_SERVICES":     "life-hub=https://id.example/realms/home|life-hub-events",
	}
	for key, value := range changes {
		values[key] = value
	}
	return func(key string) string { return values[key] }
}

func TestLoadsTheAccountsAndServices(t *testing.T) {
	config, err := Load(environment(map[string]string{"ASSISTANT_SHUTDOWN_DRAIN_SECONDS": "5"}))
	if err != nil {
		t.Fatal(err)
	}
	if config.Port != 9200 || config.ShutdownDrain != 5*time.Second {
		t.Errorf("unexpected defaults: %+v", config)
	}
	if len(config.Access.Owners) != 2 || config.Access.Owners[1].Subject != "user-2" {
		t.Errorf("unexpected owners: %+v", config.Access.Owners)
	}
	if config.Access.Services["life-hub"].ClientID != "life-hub-events" {
		t.Errorf("unexpected services: %+v", config.Access.Services)
	}
}

func TestRefusesAnUnsafeOrBrokenConfiguration(t *testing.T) {
	cases := map[string]map[string]string{
		"ASSISTANT_DATABASE_URL":           {"ASSISTANT_DATABASE_URL": ""},
		"PORT":                             {"PORT": "nine"},
		"ASSISTANT_SHUTDOWN_DRAIN_SECONDS": {"ASSISTANT_SHUTDOWN_DRAIN_SECONDS": "61"},
		"at least one account":             {"ASSISTANT_OWNERS": ""},
		"issuer|client|subject":            {"ASSISTANT_OWNERS": "https://id.example/realms/home|app"},
		"name=issuer|client":               {"ASSISTANT_SERVICES": "Life Hub=https://id.example|x"},
		"twice":                            {"ASSISTANT_SERVICES": "a=https://id.example/r|x,a=https://id.example/r|y"},
		"more than one place":              {"ASSISTANT_SERVICES": "a=https://id.example/realms/home|app"},
	}
	for want, changes := range cases {
		if _, err := Load(environment(changes)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v: got %v, want an error with %q", changes, err, want)
		}
	}
}

func TestReadsHowToReachTheServices(t *testing.T) {
	reachable := map[string]string{
		"ASSISTANT_SERVICE_ADDRESSES": "life-hub=https://home.example:8444",
		"ASSISTANT_CLIENT_ISSUER":     "https://id.example/realms/home",
		"ASSISTANT_CLIENT_ID":         "assistant-core",
		"ASSISTANT_CLIENT_SECRET":     "secret",
	}
	config, err := Load(environment(reachable))
	if err != nil || config.Addresses["life-hub"] != "https://home.example:8444" || config.Location.String() != "America/Sao_Paulo" {
		t.Fatalf("got %+v, %v", config, err)
	}
	for key, value := range map[string]string{
		"ASSISTANT_CLIENT_SECRET": "", "ASSISTANT_SERVICE_ADDRESSES": "other=https://x.example", "ASSISTANT_TIME_ZONE": "Nowhere/City",
	} {
		changed := map[string]string{key: value}
		for name, standard := range reachable {
			if name != key {
				changed[name] = standard
			}
		}
		if _, err := Load(environment(changed)); err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("%s=%q: got %v", key, value, err)
		}
	}
}
