package handlers

import (
	"fmt"
	"os"

	litmus "github.com/williamokano/litmus-chaos-thin-client"
)

// gitAuth reads the credentials that -auth needs, and no others: the variables may be set
// for another repository. The secrets are not flags for the same reason as newPassword.
func gitAuth(o Options) (litmus.GitAuth, error) {
	auth := litmus.GitAuth{Type: litmus.GitAuthType(o.Auth)}
	switch auth.Type {
	case litmus.GitAuthTypeToken:
		auth.Token = os.Getenv("LITMUS_CHAOS_GIT_TOKEN")
	case litmus.GitAuthTypeBasic:
		auth.Username, auth.Password = o.Username, os.Getenv("LITMUS_CHAOS_GIT_PASSWORD")
	case litmus.GitAuthTypeSSH:
		if o.SSHKeyFile == "" {
			break // the client reports the missing key
		}
		key, err := os.ReadFile(o.SSHKeyFile)
		if err != nil {
			return auth, fmt.Errorf("read SSH key: %w", err)
		}
		auth.SSHPrivateKey = string(key)
	}
	return auth, nil
}
