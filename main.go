package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"

	internal "dango/internal"

	"github.com/pelletier/go-toml"
)

func main() {
	ensureDBExists()

	if len(os.Args) < 2 {
		fmt.Println("Usage: dango <command>")
		return
	}

	command := os.Args[1]

	switch command {
	case "stick":
		files := readInput()
		internal.ViewDBItems(files)
	case "stuck":
		db := internal.ViewDB(internal.Path)
		internal.ViewDBItems(db.Items)
	case "drop":
		internal.RemoveAllItems()
	case "serve":
		internal.OutputSelectedItems()
	case "box":
		// prompt user to create new toml
		// list dangos to edit
		//
	default:
		//TODO add option for multiple dangos and make this i select of dangos
		// alt command will be box
		fmt.Println("🍡 No command provided <stick |stuck | serve | drop>")
	}
}

func ensureDBExists() {
	if _, err := os.Stat(internal.Path); os.IsNotExist(err) {
		dir := filepath.Dir(internal.Path)
		if err := os.MkdirAll(dir, 0755); err != nil {
			fmt.Fprintf(os.Stderr, "Error creating directory: %v\n", err)
			os.Exit(1)
		}

		emptyDB := internal.MyDB{Items: []string{}}
		data, err := toml.Marshal(emptyDB)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error marshaling empty DB: %v\n", err)
			os.Exit(1)
		}

		if err := os.WriteFile(internal.Path, data, 0644); err != nil {
			fmt.Fprintf(os.Stderr, "Error creating dango.toml: %v\n", err)
			os.Exit(1)
		}

		fmt.Println("Created new dango.toml file.")
	}
}

func readInput() []string {
	var input []string
	HasPipedInput := internal.HasInputFromPipe()
	if !HasPipedInput {
		// If no input from stdin, fallback to listing files in the folder
		files, err := internal.ListDirectoryContents(false)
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

