# ksef-fa3-validator

Zero-dependency Go library and CLI for local structural and business-rule validation of Polish **KSeF FA(2) / FA(3)** XML invoices, plus official Ministry of Finance SHA-256 QR verification URL generation.

Built by [Antoni Borawski — Miscat.tech](https://miscat.tech/pl/) as an open-source companion to the browser-based [KSeF XML Batch Viewer & CSV Exporter](https://miscat.tech/pl/narzedzia/podglad-faktury-ksef/).

## What it validates (100% locally, zero network calls)

- **XML well-formedness & root tag**: namespace-agnostic parsing of `<Faktura>` for FA(2) and FA(3).
- **Polish NIP mod-11 checksum**: seller (`Podmiot1`) and Polish buyer (`Podmiot2`) tax IDs.
- **Polish NRB / PL IBAN mod-97 checksum**: bank account numbers in `<Platnosc>/<RachunekBankowy>/<NrRB>`.
- **Net / VAT / Gross reconciliation**: compares sum of `P_13_*` + `P_14_*` against `P_15` within `0.02` rounding tolerance.
- **Correction invoice (`KOR`) sanity check**: warns if `<PrzyczynaKorekty>` is missing.
- **Official MF KSeF 2.0 SHA-256 verification URL**: computes the Base64URL SHA-256 digest of the raw XML and constructs `https://qr.ksef.mf.gov.pl/invoice/{NIP}/{DD-MM-YYYY}/{hash}`.

> Note: This package performs fast structural and business-rule validation. It does not replace official Ministry of Finance XSD schema validation or cryptographic certificate checks.

## Benchmark

Measured on Apple M4 (`go1.26.2 darwin/arm64`, zero external dependencies):

```text
go test -bench=. -benchmem ./...
BenchmarkValidateFA3-10    67482    16007 ns/op    12646 B/op    357 allocs/op
```

~16 microseconds per FA(3) XML invoice (~62,000 invoices/second per core).

## CLI Usage

```bash
go install github.com/antek80/ksef-fa3-validator/cmd/ksef-validate@latest

# Validate one or more KSeF XML files
ksef-validate invoice1.xml invoice2.xml

# JSON output for CI/CD or ERP pre-flight pipelines
ksef-validate -json invoice1.xml
```

Exit code is `0` when all invoices pass validation and `1` if any invoice has an error.

## Library Usage

```go
package main

import (
	"fmt"
	"os"

	ksef "github.com/antek80/ksef-fa3-validator"
)

func main() {
	raw, _ := os.ReadFile("invoice.xml")
	rep := ksef.Validate(raw)
	fmt.Printf("valid=%v number=%s gross=%.2f %s mf_url=%s\n",
		rep.Valid, rep.InvoiceNumber, rep.GrossTotal, rep.Currency, rep.MFVerifyURL)
}
```

## License

MIT — see [LICENSE](LICENSE).
