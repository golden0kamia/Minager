// Commande devdb : lance un PostgreSQL embarqué pour le développement local
// (aucune installation requise ; binaires téléchargés au premier lancement).
//
//	go run . [-port 5433] [-dir ~/.cache/minager-devdb]
//
// Puis : MINAGER_DATABASE_URL=postgres://minager:minager@localhost:5433/minager?sslmode=disable
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	embeddedpostgres "github.com/fergusstrange/embedded-postgres"
)

func main() {
	home, _ := os.UserHomeDir()
	port := flag.Uint("port", 5433, "port d'écoute")
	dir := flag.String("dir", filepath.Join(home, ".cache", "minager-devdb"), "répertoire des données et binaires (hors exFAT)")
	flag.Parse()

	pg := embeddedpostgres.NewDatabase(embeddedpostgres.DefaultConfig().
		Version(embeddedpostgres.V16).
		Port(uint32(*port)).
		Username("minager").Password("minager").Database("minager").
		RuntimePath(filepath.Join(*dir, "runtime")).
		DataPath(filepath.Join(*dir, "data")).
		BinariesPath(filepath.Join(*dir, "bin")).
		CachePath(filepath.Join(*dir, "cache")))
	if err := pg.Start(); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("PostgreSQL prêt : postgres://minager:minager@localhost:%d/minager?sslmode=disable\n", *port)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig
	if err := pg.Stop(); err != nil {
		log.Fatal(err)
	}
}
