package converter

// Dot1XConfig is an 802.1X authenticator: a client on one of the named ports
// signs in before the port carries its traffic.
type Dot1XConfig struct {
	// Enabled asks for the sign-in. It has no effect yet: the ports let every
	// client on.
	Enabled bool `yaml:"enabled,omitempty"`

	// Ports are the interfaces of this device that ask for it.
	Ports []string `yaml:"ports,omitempty"`

	// Server is the IPv4 address of the RADIUS server the switch asks. An
	// address nothing answers at is allowed: it is a server that is down.
	Server string `yaml:"server,omitempty"`

	// SharedSecret is this switch's half of the RADIUS secret. A value other
	// than the server's is allowed: it is a misconfigured switch. Simulated
	// credentials only.
	SharedSecret string `yaml:"shared_secret,omitempty"`
}

// RADIUSConfig is a RADIUS server with its switches and users.
type RADIUSConfig struct {
	// Enabled answers RADIUS on UDP 1812 and 1813. It has no effect yet:
	// nothing answers there.
	Enabled bool `yaml:"enabled,omitempty"`

	// AllowMD5 also offers EAP-MD5, which proves nothing about the server. PEAP
	// is always offered first.
	AllowMD5 bool `yaml:"allow_md5,omitempty"`

	// Clients are the switches the server answers.
	Clients []RADIUSClient `yaml:"clients,omitempty"`

	// Users are the accounts that can sign in.
	Users []RADIUSUser `yaml:"users,omitempty"`
}

// RADIUSClient is one switch a RADIUS server answers.
type RADIUSClient struct {
	// Address is the IPv4 address the switch asks from.
	Address string `yaml:"address" validate:"required"`

	// SharedSecret is the server's half of the secret it shares with this
	// switch. Simulated credentials only.
	SharedSecret string `yaml:"shared_secret" validate:"required"`
}

// RADIUSUser is one account that can sign in.
type RADIUSUser struct {
	// Username is the name the client signs in with.
	Username string `yaml:"username" validate:"required"`

	// Password is the account password. Simulated credentials only, never a
	// real one.
	Password string `yaml:"password" validate:"required"`
}
