package bootstrap

import (
	"os"
	"path/filepath"
)

// UseInstallDir runs a released binary from the folder it's installed in, so `/opt/sesame/sesame doctor` finds its
// .env, public and storage folders whatever the working directory. A source checkout, Laravel Cloud and a working
// directory that is already an install keep the working directory.
func UseInstallDir() {
	if os.Getenv("LARAVEL_CLOUD") != "" {
		return
	}
	working, err := os.Getwd()
	if err != nil || isInstall(working) || inSourceTree(working) {
		return
	}
	executable, err := os.Executable()
	if err != nil {
		return
	}
	if executable, err = filepath.EvalSymlinks(executable); err != nil {
		return
	}
	if dir := filepath.Dir(executable); isInstall(dir) {
		_ = os.Chdir(dir)
	}
}

func isInstall(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, "public"))

	return err == nil && info.IsDir()
}

func inSourceTree(dir string) bool {
	for ; ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return true
		}
		if dir == filepath.Dir(dir) {
			return false
		}
	}
}
