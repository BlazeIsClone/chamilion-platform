// Package brand loads the platform (white-label) brand for this deployment.
// No product name is ever hardcoded: everything user facing reads from here.
package brand

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"
)

type Icon struct {
	Src   string `json:"src"`
	Sizes string `json:"sizes"`
	Type  string `json:"type"`
}

type Theme struct {
	// Colors are CSS custom property values keyed by shadcn token name
	// (background, foreground, primary, primary-foreground, accent, ...).
	Colors     map[string]string `json:"colors"`
	FontFamily string            `json:"font_family"`
	Radius     string            `json:"radius,omitempty"`
}

type LegalURLs struct {
	Terms   string `json:"terms"`
	Privacy string `json:"privacy"`
}

type Brand struct {
	ProductName          string    `json:"product_name"`
	AppURL               string    `json:"app_url"`
	PublicInvoiceURL     string    `json:"public_invoice_url"`
	APIURL               string    `json:"api_url"`
	LogoURL              string    `json:"logo_url"`
	FaviconURL           string    `json:"favicon_url"`
	PWAIcons             []Icon    `json:"pwa_icons"`
	Theme                Theme     `json:"theme"`
	SupportEmail         string    `json:"support_email"`
	EmailFromName        string    `json:"email_from_name"`
	EmailFromAddress     string    `json:"email_from_address"`
	LegalURLs            LegalURLs `json:"legal_urls"`
	MCPServerName        string    `json:"mcp_server_name"`
	MCPServerDescription string    `json:"mcp_server_description"`
	// ShowPlatformFooter controls the small "Sent with {product_name}" footer on
	// customer-facing invoices and public pages.
	ShowPlatformFooter bool `json:"show_platform_footer"`
}

func Load(path string) (Brand, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Brand{}, fmt.Errorf("read brand file: %w", err)
	}
	return Parse(raw)
}

func Parse(raw []byte) (Brand, error) {
	var b Brand
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&b); err != nil {
		return Brand{}, fmt.Errorf("parse brand file: %w", err)
	}
	return b, b.Validate()
}

func (b Brand) Validate() error {
	var problems []string
	req := map[string]string{
		"product_name": b.ProductName, "app_url": b.AppURL, "public_invoice_url": b.PublicInvoiceURL,
		"api_url": b.APIURL, "logo_url": b.LogoURL, "favicon_url": b.FaviconURL,
		"support_email": b.SupportEmail, "email_from_name": b.EmailFromName,
		"email_from_address": b.EmailFromAddress, "legal_urls.terms": b.LegalURLs.Terms,
		"legal_urls.privacy": b.LegalURLs.Privacy, "mcp_server_name": b.MCPServerName,
		"mcp_server_description": b.MCPServerDescription, "theme.font_family": b.Theme.FontFamily,
	}
	for k, v := range req {
		if strings.TrimSpace(v) == "" {
			problems = append(problems, k+" is required")
		}
	}
	for k, v := range map[string]string{"app_url": b.AppURL, "public_invoice_url": b.PublicInvoiceURL, "api_url": b.APIURL} {
		if u, err := url.Parse(v); v != "" && (err != nil || u.Scheme == "" || u.Host == "") {
			problems = append(problems, k+" must be an absolute URL")
		}
	}
	for _, tok := range []string{"primary", "primary-foreground", "accent", "background", "foreground"} {
		if b.Theme.Colors[tok] == "" {
			problems = append(problems, "theme.colors."+tok+" is required")
		}
	}
	if len(b.PWAIcons) == 0 {
		problems = append(problems, "pwa_icons needs at least one icon")
	}
	if len(problems) > 0 {
		return fmt.Errorf("invalid brand config: %s", strings.Join(problems, "; "))
	}
	return nil
}
