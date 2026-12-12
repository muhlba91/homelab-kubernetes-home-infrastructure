package flatcar

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/rs/zerolog/log"
)

const (
	// k3sReleaseURL is the download URL of a k3s release asset; arguments: version, asset name.
	k3sReleaseURL = "https://github.com/k3s-io/k3s/releases/download/%s/%s"
	// versionsFile pins the k3s version for all sites; the system-upgrade-controller Plan reads it too.
	versionsFile = "./cluster-bootstrap/common/upgrades/versions.env"
	// k3sVersionKey is the key of the k3s version in versions.env.
	k3sVersionKey = "K3S_VERSION"
	// checksumTimeout is the timeout for downloading the k3s checksum file.
	checksumTimeout = 30 * time.Second
)

// k3sRelease defines the k3s binary to install.
type k3sRelease struct {
	// Version is the k3s version, for example v1.37.3+k3s1.
	Version string
	// URL is the download URL of the k3s binary.
	URL string
	// SHA256 is the SHA-256 checksum of the k3s binary.
	SHA256 string
}

// readK3sRelease reads the pinned k3s version from versions.env and looks up the binary's checksum.
func readK3sRelease() (*k3sRelease, error) {
	version, errVersion := readEnvValue(versionsFile, k3sVersionKey)
	if errVersion != nil {
		log.Error().Err(errVersion).Msgf("[flatcar][k3s] failed to read %s from %q", k3sVersionKey, versionsFile)
		return nil, errVersion
	}

	release := strings.ReplaceAll(version, "+", "%2B")
	checksumURL := fmt.Sprintf(k3sReleaseURL, release, "sha256sum-amd64.txt")
	checksum, errChecksum := fetchChecksum(checksumURL, "k3s")
	if errChecksum != nil {
		log.Error().Err(errChecksum).Msgf("[flatcar][k3s] failed to fetch the k3s checksum from %q", checksumURL)
		return nil, errChecksum
	}

	return &k3sRelease{
		Version: version,
		URL:     fmt.Sprintf(k3sReleaseURL, release, "k3s"),
		SHA256:  checksum,
	}, nil
}

// readEnvValue returns the value of a key in a KEY=VALUE file, ignoring comments and blank lines.
// path: the path of the file.
// key: the key to look up.
func readEnvValue(path string, key string) (string, error) {
	f, errOpen := os.Open(path)
	if errOpen != nil {
		return "", errOpen
	}
	defer func() { _ = f.Close() }()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		k, v, found := strings.Cut(strings.TrimSpace(scanner.Text()), "=")
		if found && k == key {
			return v, nil
		}
	}
	if errScan := scanner.Err(); errScan != nil {
		return "", errScan
	}

	return "", fmt.Errorf("%q not found in %q", key, path)
}

// fetchChecksum downloads a sha256sum file and returns the checksum of the named file.
// url: the URL of the sha256sum file.
// name: the file name to look up.
func fetchChecksum(url string, name string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), checksumTimeout)
	defer cancel()

	req, errReq := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if errReq != nil {
		return "", errReq
	}
	resp, errDo := http.DefaultClient.Do(req)
	if errDo != nil {
		return "", errDo
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unexpected status %q", resp.Status)
	}
	body, errBody := io.ReadAll(resp.Body)
	if errBody != nil {
		return "", errBody
	}

	for line := range strings.Lines(string(body)) {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[1] == name {
			return fields[0], nil
		}
	}

	return "", fmt.Errorf("no checksum for %q", name)
}
