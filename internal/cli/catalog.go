package cli

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/udit19199/relay/internal/registry"
)

func runCatalog(args []string) int {
	if len(args) == 1 && (args[0] == "help" || args[0] == "--help" || args[0] == "-h") {
		printCatalogUsage(os.Stdout)
		return 0
	}
	if len(args) >= 2 && args[0] == "fetch" {
		switch args[1] {
		case "codex":
			return runCatalogFetchCodex(args[2:])
		case "devin":
			return runCatalogFetchDevin(args[2:])
		}
	}
	if len(args) >= 2 && args[0] == "validate" && args[1] == "codex" {
		return runCatalogValidateCodex(args[2:])
	}
	printCatalogUsage(os.Stderr)
	return 1
}

func printCatalogUsage(out *os.File) {
	fmt.Fprint(out, `usage:
  relay catalog fetch codex [--auths-dir path] [--config path] [--output path] [--client-version version] [--pretty=false]
  relay catalog fetch devin [--auths-dir path] [--config path] [--output path] [--raw] [--pretty=false]
  relay catalog validate codex --file path
`)
}

func runCatalogValidateCodex(args []string) int {
	flags := flag.NewFlagSet("relay catalog validate codex", flag.ContinueOnError)
	var inputPath string
	flags.StringVar(&inputPath, "file", "", "Codex client model catalog JSON file")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}

	if strings.TrimSpace(inputPath) == "" {
		fmt.Fprintln(os.Stderr, "error: --file is required")
		return 2
	}
	data, err := os.ReadFile(inputPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: read %s: %v\n", inputPath, err)
		return 1
	}
	if err = registry.ValidateCodexClientModelsJSON(data); err != nil {
		fmt.Fprintf(os.Stderr, "error: invalid Codex client model catalog %s: %v\n", inputPath, err)
		return 1
	}
	fmt.Printf("Validated Codex client model catalog: %s\n", inputPath)
	return 0
}
