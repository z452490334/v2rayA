package db

import (
	"database/sql"
	"testing"
)

func TestObservatoryProbesStoreAndReplace(t *testing.T) {
	database, err := sql.Open(sqliteDriverName, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	database.SetMaxOpenConns(1)
	if err := InitSchema(database); err != nil {
		t.Fatal(err)
	}
	if err := addObservatoryProbes(database,
		ObservatoryProbe{Outbound: "proxy", Tag: "『a』", TriedAt: 100, Alive: true, Delay: 20},
		ObservatoryProbe{Outbound: "proxy", Tag: "『a』", TriedAt: 200, Alive: false, Delay: 99999999, Error: "timeout"},
		ObservatoryProbe{Outbound: "proxy", Tag: "『b』", TriedAt: 150, Alive: true, Delay: 40},
	); err != nil {
		t.Fatal(err)
	}
	if err := addObservatoryProbes(database, ObservatoryProbe{Outbound: "proxy", Tag: "『a』", TriedAt: 100, Alive: false, Delay: 99999999, Error: "replaced"}); err != nil {
		t.Fatal(err)
	}
	probes, err := getObservatoryProbes(database, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(probes) != 3 {
		t.Fatalf("probes = %+v", probes)
	}
	if probes[0].Alive || probes[0].Error != "replaced" {
		t.Fatalf("replaced probe = %+v", probes[0])
	}
	if probes[1].Tag != "『b』" || probes[1].Delay != 40 {
		t.Fatalf("probe = %+v", probes[1])
	}
	if err := deleteObservatoryProbesBefore(database, 200); err != nil {
		t.Fatal(err)
	}
	probes, err = getObservatoryProbes(database, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(probes) != 1 || probes[0].TriedAt != 200 {
		t.Fatalf("remaining probes = %+v", probes)
	}
}
