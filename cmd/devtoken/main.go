// Command devtoken mints a local bearer token for APP_AUTH_MODE=dev.
//
//	go run ./cmd/devtoken -user alice
//
// The subject is "dev|<user>" and the email "<user>@example.test" unless overridden.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/blazeisclone/chamilion-platform/internal/platform/auth"
)

func main() {
	user := flag.String("user", "", "short user handle, e.g. alice (required)")
	email := flag.String("email", "", "email (default <user>@example.test)")
	name := flag.String("name", "", "display name (default <user>)")
	ttl := flag.Duration("ttl", 12*time.Hour, "token lifetime")
	flag.Parse()

	secret := os.Getenv("APP_DEV_AUTH_SECRET")
	if *user == "" || len(secret) < 16 {
		fmt.Fprintln(os.Stderr, "usage: APP_DEV_AUTH_SECRET=<16+ chars> devtoken -user <handle>")
		os.Exit(2)
	}
	if env := os.Getenv("APP_ENV"); env == "production" || env == "staging" {
		fmt.Fprintln(os.Stderr, "devtoken refuses to run with APP_ENV="+env)
		os.Exit(2)
	}
	if *email == "" {
		*email = *user + "@example.test"
	}
	if *name == "" {
		*name = *user
	}
	tok, err := auth.NewDev(secret).Mint("dev|"+*user, *email, *name, *ttl)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(tok)
}
