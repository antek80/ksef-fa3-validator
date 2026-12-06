package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	ksef "github.com/antek80/ksef-fa3-validator"
)

func main() {
	asJSON := flag.Bool("json", false, "output validation reports as JSON")
	flag.Parse()

	files := flag.Args()
	if len(files) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: ksef-validate [-json] <invoice1.xml> [invoice2.xml ...]")
		os.Exit(2)
	}

	type fileReport struct {
		File   string      `json:"file"`
		Report ksef.Report `json:"report"`
	}

	results := make([]fileReport, 0, len(files))
	hasErr := false

	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "ERR %s: %v\n", path, err)
			hasErr = true
			continue
		}
		rep := ksef.Validate(raw)
		if !rep.Valid {
			hasErr = true
		}
		results = append(results, fileReport{File: path, Report: rep})
	}

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(results)
	} else {
		for _, r := range results {
			status := "OK"
			if !r.Report.Valid {
				status = "ERROR"
			}
			fmt.Printf("[%s] %s | %s | %s | %.2f %s\n",
				status, r.File, r.Report.Schema, r.Report.InvoiceNumber, r.Report.GrossTotal, r.Report.Currency)
			for _, c := range r.Report.Checks {
				if c.Severity != ksef.SeverityOK {
					fmt.Printf("  - [%s] %s: %s\n", c.Severity, c.Code, c.Message)
				}
			}
			if r.Report.MFVerifyURL != "" {
				fmt.Printf("  - MF QR Verify: %s\n", r.Report.MFVerifyURL)
			}
		}
	}

	if hasErr {
		os.Exit(1)
	}
}
