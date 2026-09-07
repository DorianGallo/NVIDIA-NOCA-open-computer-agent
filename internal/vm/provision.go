package vm

import (
	"fmt"
)

type CloudInitOptions struct {
	Username string
}

const cloudInitTemplate = `#cloud-config
package_update: false
package_upgrade: false
`

func BuildCloudInit(opts CloudInitOptions) (string, error) {
	if opts.Username == "" {
		return "", fmt.Errorf("cloud-init username is required")
	}
	return cloudInitTemplate, nil
}
