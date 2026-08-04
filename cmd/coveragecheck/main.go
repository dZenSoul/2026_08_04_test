// Command coveragecheck enforces the minimum statement coverage in a Go profile.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
)

func main() {
	profile := flag.String("profile", "service.cover", "coverage profile path")
	minimum := flag.Float64("minimum", 85, "minimum statement coverage percentage")
	flag.Parse()

	file, err := os.Open(*profile)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	defer file.Close()

	var statements, covered uint64
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) != 3 || strings.HasPrefix(fields[0], "mode:") {
			continue
		}
		count, countErr := strconv.ParseUint(fields[1], 10, 64)
		runs, runsErr := strconv.ParseUint(fields[2], 10, 64)
		if countErr != nil || runsErr != nil {
			fmt.Fprintln(os.Stderr, "invalid coverage line:", scanner.Text())
			os.Exit(2)
		}
		statements += count
		if runs > 0 {
			covered += count
		}
	}
	if err = scanner.Err(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	percent := float64(covered) * 100 / float64(statements)
	fmt.Printf("critical service coverage: %.1f%% (minimum %.1f%%)\n", percent, *minimum)
	if percent+0.00001 < *minimum {
		os.Exit(1)
	}
}
