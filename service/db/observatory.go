package db

import (
	"database/sql"
	"fmt"
)

// ObservatoryProbe is one probe result from the core's observatory.
type ObservatoryProbe struct {
	Outbound string
	Tag      string
	TriedAt  int64
	Alive    bool
	Delay    int64
	Error    string
}

// AddObservatoryProbes stores probe results; the same attempt replaces its row.
func AddObservatoryProbes(probes ...ObservatoryProbe) error {
	return addObservatoryProbes(GetDB(), probes...)
}

func addObservatoryProbes(database *sql.DB, probes ...ObservatoryProbe) error {
	if len(probes) == 0 {
		return nil
	}
	tx, err := database.Begin()
	if err != nil {
		return fmt.Errorf("begin observatory transaction: %w", err)
	}
	defer tx.Rollback()
	for _, probe := range probes {
		alive := 0
		if probe.Alive {
			alive = 1
		}
		if _, err := tx.Exec(`INSERT OR REPLACE INTO observatory_probe (outbound, tag, tried_at, alive, delay, error)
			VALUES (?, ?, ?, ?, ?, ?)`, probe.Outbound, probe.Tag, probe.TriedAt, alive, probe.Delay, probe.Error); err != nil {
			return fmt.Errorf("add observatory probe for %s/%s: %w", probe.Outbound, probe.Tag, err)
		}
	}
	return tx.Commit()
}

// GetObservatoryProbes returns the probes attempted at or after since.
func GetObservatoryProbes(since int64) (probes []ObservatoryProbe, err error) {
	return getObservatoryProbes(GetDB(), since)
}

func getObservatoryProbes(database *sql.DB, since int64) (probes []ObservatoryProbe, err error) {
	rows, err := database.Query(`SELECT outbound, tag, tried_at, alive, delay, error FROM observatory_probe WHERE tried_at >= ? ORDER BY tried_at`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var probe ObservatoryProbe
		var alive int
		if err := rows.Scan(&probe.Outbound, &probe.Tag, &probe.TriedAt, &alive, &probe.Delay, &probe.Error); err != nil {
			return nil, err
		}
		probe.Alive = alive != 0
		probes = append(probes, probe)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return probes, nil
}

// DeleteObservatoryProbesBefore drops probe rows attempted before cutoff.
func DeleteObservatoryProbesBefore(cutoff int64) error {
	return deleteObservatoryProbesBefore(GetDB(), cutoff)
}

func deleteObservatoryProbesBefore(database *sql.DB, cutoff int64) error {
	_, err := database.Exec(`DELETE FROM observatory_probe WHERE tried_at < ?`, cutoff)
	return err
}
