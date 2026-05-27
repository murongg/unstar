package cmd

import (
	"fmt"
	"strings"
)

func commandError(lines []string) error {
	return fmt.Errorf(strings.Join(lines, "\n"))
}
