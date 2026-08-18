package internal

import (
	"bufio"
	"fmt"
	"os"
)

func ReadInput() []string {
	var input []string
	HasPipedInput := HasInputFromPipe()
	if !HasPipedInput {
		// If no input from stdin, fallback to listing files in the folder
		files, err := ListDirectoryContents(false)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error getting files in folder: %v\n", err)
			os.Exit(1)
		}
		input = files
	} else {
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
			input = append(input, scanner.Text())
		}
	}
	return input
}
