package output

import (
	"fmt"
	"os"
)

// CheckPath rejects directories at model file paths before generation.
func CheckPath(path string) error {
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("model output %q is a directory", path)
	}
	return nil
}
