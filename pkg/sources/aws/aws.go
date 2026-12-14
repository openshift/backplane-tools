package aws

import (
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"

	"github.com/openshift/backplane-tools/pkg/utils"
)

func DownloadAWSCLIRelease(downloadURL string, fileExtension string, dir string) error {
	u, err := url.Parse(downloadURL)
	if err != nil || u.Scheme != "https" || u.Host != "awscli.amazonaws.com" || u.User != nil {
		return fmt.Errorf("invalid AWS CLI download URL: %q", downloadURL)
	}
	response, err := http.Get(u.String()) // #nosec G107 -- The initial HTTPS host is validated above.
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("AWS CLI download returned HTTP %d", response.StatusCode)
	}

	// Create the output file
	filePath := filepath.Join(dir, "aws-cli"+fileExtension)
	return utils.WriteFile(response.Body, filePath, 0o755)
}
