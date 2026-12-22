package flatcar

import "os"

const (
	// sshUser is the user that Pulumi and the owner log in as.
	sshUser = "core"
	// secretFileMode is the mode of written files that hold secrets.
	secretFileMode os.FileMode = 0o600
	// nodeTimeout covers the manual install, a reset and the first boot of the node.
	nodeTimeout = "60m"
)
