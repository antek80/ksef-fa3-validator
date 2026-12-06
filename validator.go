package ksef

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

// Severity indicates whether a diagnostic check passed, warned, or failed.
type Severity string

const (
	SeverityOK   Severity = "ok"
	SeverityWarn Severity = "warn"
	SeverityErr  Severity = "error"
)

// Check represents a single structural or business-rule verification result.
type Check struct {
	Code     string   `json:"code"`
	Severity Severity `json:"severity"`
	Message  string   `json:"message"`
}

// Report contains parsed metadata and validation results for a KSeF FA(2)/FA(3) XML invoice.
type Report struct {
	Valid           bool    `json:"valid"`
	Schema          string  `json:"schema,omitempty"`
	InvoiceType     string  `json:"invoice_type,omitempty"`
	InvoiceNumber   string  `json:"invoice_number,omitempty"`
	IssueDate       string  `json:"issue_date,omitempty"`
	Currency        string  `json:"currency,omitempty"`
	SellerName      string  `json:"seller_name,omitempty"`
	SellerNIP       string  `json:"seller_nip,omitempty"`
	BuyerName       string  `json:"buyer_name,omitempty"`
	BuyerNIP        string  `json:"buyer_nip,omitempty"`
	NetTotal        float64 `json:"net_total"`
	VATTotal        float64 `json:"vat_total"`
	GrossTotal      float64 `json:"gross_total"`
	BankAccount     string  `json:"bank_account,omitempty"`
	SHA256Base64URL string  `json:"sha256_base64url,omitempty"`
	MFVerifyURL     string  `json:"mf_verify_url,omitempty"`
	Checks          []Check `json:"checks"`
}

// xmlNode is a lightweight namespace-agnostic DOM tree for KSeF XML parsing.
type xmlNode struct {
	Name     string
	Attrs    map[string]string
	Text     string
	Children []*xmlNode
}

func (n *xmlNode) child(localName string) *xmlNode {
	if n == nil {
		return nil
	}
	for _, c := range n.Children {
		if c.Name == localName {
			return c
		}
	}
	return nil
}

func (n *xmlNode) pathText(path ...string) string {
	cur := n
	for _, seg := range path {
		cur = cur.child(seg)
		if cur == nil {
			return ""
		}
	}
	return strings.TrimSpace(cur.Text)
}

func parseTree(rawXML []byte) (*xmlNode, error) {
	dec := xml.NewDecoder(bytes.NewReader(rawXML))
	var stack []*xmlNode
	var root *xmlNode

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			node := &xmlNode{Name: t.Name.Local}
			if len(t.Attr) > 0 {
				node.Attrs = make(map[string]string, len(t.Attr))
				for _, a := range t.Attr {
					node.Attrs[a.Name.Local] = a.Value
				}
			}
			if len(stack) == 0 {
				root = node
			} else {
				parent := stack[len(stack)-1]
				parent.Children = append(parent.Children, node)
			}
			stack = append(stack, node)
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].Text += string(t)
			}
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	if root == nil {
		return nil, fmt.Errorf("empty XML document")
	}
	return root, nil
}

func parseAmount(s string) (float64, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", "."))
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

// Validate parses and validates a Polish KSeF FA(2)/FA(3) XML invoice locally with zero network calls.
func Validate(rawXML []byte) Report {
	rep := Report{Valid: true}
	add := func(code string, sev Severity, msg string) {
		rep.Checks = append(rep.Checks, Check{Code: code, Severity: sev, Message: msg})
		if sev == SeverityErr {
			rep.Valid = false
		}
	}

	root, err := parseTree(rawXML)
	if err != nil {
		add("XML_PARSE", SeverityErr, fmt.Sprintf("XML syntax error: %v", err))
		return rep
	}
	if root.Name != "Faktura" {
		add("ROOT_TAG", SeverityErr, fmt.Sprintf("expected root element <Faktura>, got <%s>", root.Name))
		return rep
	}

	// 1. Header / Schema version
	naglowek := root.child("Naglowek")
	kodForm := naglowek.child("KodFormularza")
	if kodForm != nil {
		sysCode := kodForm.Attrs["kodSystemowy"]
		if sysCode != "" {
			rep.Schema = sysCode
		} else {
			rep.Schema = strings.TrimSpace(kodForm.Text)
		}
		if strings.Contains(rep.Schema, "FA (2)") || strings.Contains(rep.Schema, "FA (3)") || strings.TrimSpace(kodForm.Text) == "FA" {
			add("SCHEMA", SeverityOK, "Recognized KSeF schema: "+rep.Schema)
		} else {
			add("SCHEMA", SeverityWarn, "Unrecognized KodFormularza: "+rep.Schema)
		}
	} else {
		add("SCHEMA", SeverityErr, "Missing <Naglowek>/<KodFormularza>")
	}

	// 2. Seller (Podmiot1)
	p1 := root.child("Podmiot1")
	rep.SellerName = p1.pathText("DaneIdentyfikacyjne", "Nazwa")
	rep.SellerNIP = p1.pathText("DaneIdentyfikacyjne", "NIP")
	if rep.SellerNIP == "" {
		add("SELLER_NIP", SeverityErr, "Missing seller NIP (<Podmiot1>/<DaneIdentyfikacyjne>/<NIP>)")
	} else if !ValidateNIP(rep.SellerNIP) {
		add("SELLER_NIP", SeverityErr, fmt.Sprintf("Invalid seller NIP mod-11 checksum: %s", rep.SellerNIP))
	} else {
		add("SELLER_NIP", SeverityOK, "Seller NIP mod-11 valid: "+CleanDigits(rep.SellerNIP))
	}

	// 3. Buyer (Podmiot2)
	p2 := root.child("Podmiot2")
	rep.BuyerName = p2.pathText("DaneIdentyfikacyjne", "Nazwa")
	rep.BuyerNIP = p2.pathText("DaneIdentyfikacyjne", "NIP")
	if rep.BuyerNIP != "" {
		if !ValidateNIP(rep.BuyerNIP) {
			add("BUYER_NIP", SeverityErr, fmt.Sprintf("Invalid buyer NIP mod-11 checksum: %s", rep.BuyerNIP))
		} else {
			add("BUYER_NIP", SeverityOK, "Buyer NIP mod-11 valid: "+CleanDigits(rep.BuyerNIP))
		}
	}

	// 4. Core invoice fields (Fa)
	fa := root.child("Fa")
	if fa == nil {
		add("FA_SECTION", SeverityErr, "Missing <Fa> section")
		return rep
	}
	rep.Currency = fa.pathText("KodWaluty")
	if rep.Currency == "" {
		rep.Currency = "PLN"
	}
	rep.IssueDate = fa.pathText("P_1")
	rep.InvoiceNumber = fa.pathText("P_2")
	rep.InvoiceType = fa.pathText("RodzajFaktury")
	if rep.InvoiceType == "" {
		rep.InvoiceType = "VAT"
	}

	if rep.IssueDate == "" {
		add("ISSUE_DATE", SeverityErr, "Missing issue date <P_1>")
	}
	if rep.InvoiceNumber == "" {
		add("INVOICE_NUMBER", SeverityErr, "Missing invoice number <P_2>")
	}

	// 5. VAT / Net / Gross reconciliation
	netTags := []string{"P_13_1", "P_13_2", "P_13_3", "P_13_4", "P_13_5", "P_13_6_1", "P_13_6_2", "P_13_6_3", "P_13_7", "P_13_8", "P_13_9", "P_13_10", "P_13_11"}
	vatTags := []string{"P_14_1", "P_14_2", "P_14_3", "P_14_4", "P_14_5"}

	var sumNet, sumVAT float64
	hasNet := false
	for _, tag := range netTags {
		if v, ok := parseAmount(fa.pathText(tag)); ok {
			sumNet += v
			hasNet = true
		}
	}
	for _, tag := range vatTags {
		if v, ok := parseAmount(fa.pathText(tag)); ok {
			sumVAT += v
		}
	}
	gross, hasGross := parseAmount(fa.pathText("P_15"))
	rep.NetTotal = math.Round(sumNet*100) / 100
	rep.VATTotal = math.Round(sumVAT*100) / 100
	rep.GrossTotal = gross

	if !hasGross {
		add("GROSS_TOTAL", SeverityErr, "Missing or invalid gross total <P_15>")
	} else if hasNet {
		expected := rep.NetTotal + rep.VATTotal
		diff := math.Abs(expected - gross)
		if diff > 0.02 {
			add("TOTALS_MATCH", SeverityErr, fmt.Sprintf("Totals mismatch: P_13+P_14=%.2f vs P_15=%.2f (diff %.2f)", expected, gross, diff))
		} else {
			add("TOTALS_MATCH", SeverityOK, fmt.Sprintf("Totals reconcile: %.2f + %.2f = %.2f %s", rep.NetTotal, rep.VATTotal, gross, rep.Currency))
		}
	}

	// 6. Bank account NRB mod-97 (optional)
	nrb := fa.pathText("Platnosc", "RachunekBankowy", "NrRB")
	if nrb != "" {
		rep.BankAccount = CleanDigits(nrb)
		if !ValidateNRB(nrb) {
			add("BANK_NRB", SeverityErr, fmt.Sprintf("Invalid Polish NRB mod-97 checksum: %s", nrb))
		} else {
			add("BANK_NRB", SeverityOK, "Bank account NRB mod-97 valid")
		}
	}

	// 7. Correction invoice sanity check
	if strings.HasPrefix(strings.ToUpper(rep.InvoiceType), "KOR") {
		if fa.pathText("PrzyczynaKorekty") == "" {
			add("KOR_REASON", SeverityWarn, "Correction invoice is missing <PrzyczynaKorekty>")
		}
	}

	// 8. Official MF KSeF 2.0 SHA-256 verification URL
	if rep.SellerNIP != "" && rep.IssueDate != "" {
		if h, u, err := ComputeVerificationURL(rawXML, rep.SellerNIP, rep.IssueDate); err == nil {
			rep.SHA256Base64URL = h
			rep.MFVerifyURL = u
		}
	}

	return rep
}
