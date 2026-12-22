package files

import "fmt"

func opened(err error) error {
	return fmt.Errorf("open the file: %w", err)
}
