// Command dbn-poc runs the Phase 0 conformance checks against one server.
//
// Use a disposable, authorized, non-production database: tables named
// dbn_poc_* are created and dropped. The password comes from DBN_PASSWORD.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"dbnyawit/internal/conformance"
	"dbnyawit/internal/domain"
)

func main() {
	var p domain.Profile
	var engine, tls string
	flag.StringVar(&engine, "engine", "mysql", "mysql, mariadb or sqlserver")
	flag.StringVar(&p.Host, "host", "localhost", "server host")
	flag.IntVar(&p.Port, "port", 0, "port (default 3306 or 1433)")
	flag.StringVar(&p.User, "user", "", "login")
	flag.StringVar(&p.Database, "database", "", "scratch database (required)")
	flag.StringVar(&tls, "tls", "verify", "verify, insecure or disabled")
	flag.StringVar(&p.TLSCAFile, "ca", "", "PEM file with the CA certificate")
	flag.Parse()
	p.Name, p.Engine, p.TLSMode = "poc", domain.Engine(engine), domain.TLSMode(tls)
	p.Normalize()
	if err := p.Validate(); err != nil || p.Database == "" {
		fmt.Fprintln(os.Stderr, "invalid arguments:", err, "(-database and -user are required)")
		os.Exit(2)
	}
	_, res := conformance.Run(context.Background(), p, os.Getenv("DBN_PASSWORD"))
	failed := 0
	for _, r := range res {
		if r.Err != nil {
			failed++
			fmt.Printf("FAIL  %-44s %v\n", r.Name, r.Err)
			continue
		}
		fmt.Printf("ok    %-44s %5d ms  %s\n", r.Name, r.Elapsed.Milliseconds(), r.Detail)
	}
	if failed > 0 {
		fmt.Printf("%d of %d checks failed\n", failed, len(res))
		os.Exit(1)
	}
}
