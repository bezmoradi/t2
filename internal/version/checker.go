package version

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/mod/semver"

	"github.com/bezmoradi/t2/internal/transcription"
)

const latestReleaseURL = "https://api.github.com/repos/bezmoradi/t2/releases/latest"

const installScriptURL = "https://github.com/bezmoradi/t2/releases/latest/download/install.sh"

const maxReleaseResponseBytes = 1 << 20

var updateCheckClient = &http.Client{Timeout: 5 * time.Second}

var updateCheckOptOuts = []string{"T2_NO_UPDATE_CHECK", "CI", "GITHUB_ACTIONS"}

func NotifyIfOutdated(w io.Writer) (checked bool) {
	if !updateCheckWanted() {
		return false
	}
	latest := CheckVersion()
	if latest == "" {
		return true
	}
	notice := fmt.Sprintf("\nT2 %s is available (you have %s). To update:\n%sSet T2_NO_UPDATE_CHECK=1 to stop this check.\n%s\n",
		latest, VERSION, updateInstructions(), UpdateMessage)
	_, _ = io.WriteString(w, notice)
	return true
}

func updateCheckWanted() bool {
	for _, env := range updateCheckOptOuts {
		if os.Getenv(env) != "" {
			return false
		}
	}
	return semver.IsValid(VERSION)
}

func CheckVersion() string {
	req, err := http.NewRequest(http.MethodGet, latestReleaseURL, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "t2/"+VERSION)
	res, err := updateCheckClient.Do(req)
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return ""
	}
	var release struct {
		TagName    string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxReleaseResponseBytes)).Decode(&release); err != nil || release.Draft || release.Prerelease {
		return ""
	}
	if !isReleaseTag(release.TagName) || semver.Compare(release.TagName, VERSION) <= 0 {
		return ""
	}
	return release.TagName
}

func isReleaseTag(tag string) bool {
	return semver.IsValid(tag) && semver.Canonical(tag) == tag && semver.Prerelease(tag) == ""
}

func updateInstructions() string {
	dir, printable := folderOfThisProgram()
	if !printable {
		return fmt.Sprintf("  curl -fsSL %s | sh\n", installScriptURL) +
			"This command installs into the default folder, so it doesn't update the t2 you are running, whose folder it can't show here. " +
			"To update this one, set T2_INSTALL_DIR to the folder that holds it.\n"
	}
	return fmt.Sprintf("  curl -fsSL %s | T2_INSTALL_DIR='%s' sh\n", installScriptURL, strings.ReplaceAll(dir, "'", `'\''`))
}

func folderOfThisProgram() (dir string, printable bool) {
	exe, err := os.Executable()
	if err != nil {
		return "", false
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return "", false
	}
	dir = filepath.Dir(exe)
	return dir, filepath.IsAbs(dir) && transcription.Sanitize(dir) == dir
}
