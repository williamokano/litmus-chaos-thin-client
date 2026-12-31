package handlers

import (
	"fmt"
	"os"

	litmus "github.com/williamokano/litmus-chaos-thin-client"
)

// gitAuth reads the credentials of a git repository. The secrets are not flags for the
// same reason as newPassword.
func gitAuth(o Options) (litmus.GitAuth, error) {
	auth := litmus.GitAuth{
		Type: litmus.GitAuthType(o.Auth), Username: o.Username,
		Token: os.Getenv("LITMUS_CHAOS_GIT_TOKEN"), Password: os.Getenv("LITMUS_CHAOS_GIT_PASSWORD"),
	}
	if o.SSHKeyFile != "" {
		key, err := os.ReadFile(o.SSHKeyFile)
		if err != nil {
			return auth, fmt.Errorf("read SSH key: %w", err)
		}
		auth.SSHPrivateKey = string(key)
	}
	return auth, nil
}
