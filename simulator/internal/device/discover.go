package device

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

const (
	CertFileName       = "certificate.pem.crt"
	PrivateKeyFileName = "private.pem.key"
	RootCAFileName     = "AmazonRootCA1.pem"
	DefaultSecretsDir  = ".local-secrets"
)

func Discover(secretsDir string) ([]string, error) {
	entries, err := os.ReadDir(secretsDir)
	if err != nil {
		return nil, fmt.Errorf("read secrets dir %s: %w", secretsDir, err)
	}
	names := make([]string, 0)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dir := filepath.Join(secretsDir, entry.Name())
		if fileExists(filepath.Join(dir, CertFileName)) &&
			fileExists(filepath.Join(dir, PrivateKeyFileName)) &&
			fileExists(filepath.Join(dir, RootCAFileName)) {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
