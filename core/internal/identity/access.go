package identity

import "fmt"

type Principal struct {
	Issuer   string
	ClientID string
	Subject  string
}

type ServiceClient struct {
	Issuer   string
	ClientID string
}

type Access struct {
	Owners   []Principal
	Services map[string]ServiceClient
}

type Caller struct {
	Owner   bool
	Service string
}

func (a Access) Check() error {
	used := map[ServiceClient]bool{}
	for _, owner := range a.Owners {
		used[ServiceClient{Issuer: owner.Issuer, ClientID: owner.ClientID}] = true
	}
	for name, client := range a.Services {
		if used[client] {
			return fmt.Errorf("the client of %s is used in more than one place", name)
		}
		used[client] = true
	}
	return nil
}

func (a Access) Issuers() []string {
	seen := map[string]bool{}
	var issuers []string
	add := func(issuer string) {
		if !seen[issuer] {
			seen[issuer] = true
			issuers = append(issuers, issuer)
		}
	}
	for _, owner := range a.Owners {
		add(owner.Issuer)
	}
	for _, client := range a.Services {
		add(client.Issuer)
	}
	return issuers
}

func (a Access) Identify(principal Principal) (Caller, bool) {
	for _, owner := range a.Owners {
		if owner == principal {
			return Caller{Owner: true}, true
		}
	}
	for name, client := range a.Services {
		if client.Issuer == principal.Issuer && client.ClientID == principal.ClientID {
			return Caller{Service: name}, true
		}
	}
	return Caller{}, false
}
