//go:build !linux

package platform

// File-provisioning trust has only been implemented for Linux. Fail closed on
// other hosts; protected environment provisioning remains available.
func readSNMPCredentialFile(string) ([]byte, error) { return nil, errSNMPProvision }
