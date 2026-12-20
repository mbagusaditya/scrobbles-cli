package cmd

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mbagusaditya/scrobbles-cli/internal/ui"
)

const (
	githubOwner     = "mbagusaditya"
	githubRepo      = "scrobbles-cli"
	latestReleaseEP = "https://api.github.com/repos/" + githubOwner + "/" + githubRepo + "/releases/latest"
)

var updateCheckOnly bool

var updateCmd = &cobra.Command{
	Use:   "update",
	Short: "Check for and install the latest scrobbles-cli release from GitHub",
	Long: `Check the latest published GitHub Release for scrobbles-cli, verify its SHA-256
checksum against checksums.txt, and replace the current executable in-place.

Use --check to inspect whether a newer version is available without modifying the binary.`,
	Args: cobra.NoArgs,
	RunE: runUpdate,
}

type ghRelease struct {
	TagName string    `json:"tag_name"`
	HTMLURL string    `json:"html_url"`
	Assets  []ghAsset `json:"assets"`
}

type ghAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

func init() {
	rootCmd.AddCommand(updateCmd)
	updateCmd.Flags().BoolVar(&updateCheckOnly, "check", false, "Only check if a newer version is available without installing")
}

func runUpdate(cmd *cobra.Command, args []string) error {
	ctx := cmd.Context()
	httpClient := &http.Client{Timeout: 45 * time.Second}

	fmt.Println(ui.Header("Check for Updates"))
	fmt.Println(ui.StatusLine("Current Version", Version, ui.StatusNeutral))

	rel, err := fetchLatestRelease(ctx, httpClient)
	if err != nil {
		return fmt.Errorf("fetch latest release: %w", err)
	}

	fmt.Println(ui.StatusLine("Latest Release", rel.TagName, ui.StatusNeutral))

	if !isNewerVersion(Version, rel.TagName) {
		fmt.Println()
		fmt.Println(ui.Success.Render("You are already running the latest version!"))
		return nil
	}

	if updateCheckOnly {
		fmt.Println()
		fmt.Println(ui.Tip(fmt.Sprintf("A newer version (%s) is available. Run 'scrobbles update' to upgrade.", rel.TagName)))
		return nil
	}

	ext := "tar.gz"
	if runtime.GOOS == "windows" {
		ext = "zip"
	}
	assetVersion := strings.TrimPrefix(rel.TagName, "v")
	archiveName := fmt.Sprintf("%s_%s_%s_%s.%s", githubRepo, assetVersion, runtime.GOOS, runtime.GOARCH, ext)

	var archiveAsset, checksumAsset *ghAsset
	for i := range rel.Assets {
		switch rel.Assets[i].Name {
		case archiveName:
			archiveAsset = &rel.Assets[i]
		case "checksums.txt":
			checksumAsset = &rel.Assets[i]
		}
	}

	if archiveAsset == nil {
		return fmt.Errorf("release %s does not include an asset for %s/%s (%s)",
			rel.TagName, runtime.GOOS, runtime.GOARCH, archiveName)
	}
	if checksumAsset == nil {
		return fmt.Errorf("release %s is missing checksums.txt", rel.TagName)
	}

	fmt.Println()
	fmt.Println(ui.Muted.Render(fmt.Sprintf("Downloading %s...", archiveName)))

	archiveData, err := downloadBytes(ctx, httpClient, archiveAsset.BrowserDownloadURL)
	if err != nil {
		return fmt.Errorf("download %s: %w", archiveName, err)
	}

	checksumData, err := downloadBytes(ctx, httpClient, checksumAsset.BrowserDownloadURL)
	if err != nil {
		return fmt.Errorf("download checksums.txt: %w", err)
	}

	if err := verifySHA256(archiveData, checksumData, archiveName); err != nil {
		return err
	}
	fmt.Println(ui.Success.Render("✓ SHA-256 checksum verified"))

	binName := "scrobbles"
	if runtime.GOOS == "windows" {
		binName = "scrobbles.exe"
	}

	var binBytes []byte
	if ext == "zip" {
		binBytes, err = extractFromZip(archiveData, binName)
	} else {
		binBytes, err = extractFromTarGz(archiveData, binName)
	}
	if err != nil {
		return fmt.Errorf("extract %s: %w", binName, err)
	}

	execPath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate current executable: %w", err)
	}
	execPath, err = filepath.EvalSymlinks(execPath)
	if err != nil {
		return fmt.Errorf("resolve executable symlink: %w", err)
	}

	if err := replaceExecutable(execPath, binBytes); err != nil {
		return err
	}

	fmt.Println()
	fmt.Println(ui.Success.Render(fmt.Sprintf("Successfully updated to %s!", rel.TagName)))
	fmt.Println(ui.KeyValues([]ui.KV{
		{Label: "Binary", Value: execPath},
		{Label: "Previous", Value: Version},
		{Label: "Installed", Value: rel.TagName, Highlight: true},
	}))
	return nil
}

func fetchLatestRelease(ctx context.Context, client *http.Client) (*ghRelease, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestReleaseEP, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "scrobbles-cli/"+Version)

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github API returned HTTP %d", resp.StatusCode)
	}

	var rel ghRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, err
	}
	if strings.TrimSpace(rel.TagName) == "" {
		return nil, fmt.Errorf("empty tag_name in latest release response")
	}
	return &rel, nil
}

func downloadBytes(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "scrobbles-cli/"+Version)

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download returned HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func verifySHA256(data, checksums []byte, targetName string) error {
	var expected string
	scanner := bufio.NewScanner(bytes.NewReader(checksums))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) >= 2 && strings.TrimPrefix(fields[1], "*") == targetName {
			expected = strings.ToLower(fields[0])
			break
		}
	}
	if expected == "" {
		return fmt.Errorf("checksum entry for %s not found in checksums.txt", targetName)
	}

	sum := sha256.Sum256(data)
	actual := hex.EncodeToString(sum[:])
	if actual != expected {
		return fmt.Errorf("SHA-256 mismatch for %s (expected %s, got %s)", targetName, expected, actual)
	}
	return nil
}

func extractFromTarGz(data []byte, targetName string) ([]byte, error) {
	gzr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer gzr.Close()

	tr := tar.NewReader(gzr)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if filepath.Base(hdr.Name) == targetName && hdr.Typeflag == tar.TypeReg {
			return io.ReadAll(tr)
		}
	}
	return nil, fmt.Errorf("%s not found in archive", targetName)
}

func extractFromZip(data []byte, targetName string) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	for _, f := range zr.File {
		if filepath.Base(f.Name) == targetName {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return io.ReadAll(rc)
		}
	}
	return nil, fmt.Errorf("%s not found in zip archive", targetName)
}

func replaceExecutable(execPath string, newBin []byte) error {
	dir := filepath.Dir(execPath)
	tmpFile, err := os.CreateTemp(dir, ".scrobbles-update-*")
	if err != nil {
		return fmt.Errorf("create temp file in %s: %w", dir, err)
	}
	tmpPath := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmpFile.Write(newBin); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("write updated binary: %w", err)
	}
	if err := tmpFile.Chmod(0o755); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("chmod updated binary: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("close temp binary: %w", err)
	}

	if runtime.GOOS == "windows" {
		// Windows locks a running executable; rename old binary first.
		oldPath := execPath + ".old"
		_ = os.Remove(oldPath)
		if err := os.Rename(execPath, oldPath); err != nil {
			return fmt.Errorf("backup existing executable: %w", err)
		}
		if err := os.Rename(tmpPath, execPath); err != nil {
			_ = os.Rename(oldPath, execPath)
			return fmt.Errorf("replace executable: %w", err)
		}
		cleanup = false
		return nil
	}

	if err := os.Rename(tmpPath, execPath); err != nil {
		return fmt.Errorf("replace executable: %w", err)
	}
	cleanup = false
	return nil
}

func isNewerVersion(current, latest string) bool {
	if strings.Contains(current, "dev") || current == "unknown" || current == "" {
		return true
	}
	curParts := parseSemver(current)
	latParts := parseSemver(latest)
	for i := range 3 {
		if latParts[i] != curParts[i] {
			return latParts[i] > curParts[i]
		}
	}
	return false
}

func parseSemver(v string) [3]int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if idx := strings.IndexAny(v, "-+"); idx != -1 {
		v = v[:idx]
	}
	parts := strings.Split(v, ".")
	var out [3]int
	for i := 0; i < len(parts) && i < 3; i++ {
		n, err := strconv.Atoi(parts[i])
		if err == nil {
			out[i] = n
		}
	}
	return out
}
