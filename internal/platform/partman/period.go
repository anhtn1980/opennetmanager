package partman

import (
	"fmt"
	"time"
)

// Strategy is the width of one partition.
type Strategy int

// The partition widths of SPEC-001 §3.8.
const (
	Daily Strategy = iota + 1
	Monthly
)

// Default number of future partitions kept ready (SPEC-001 §3.8, AC-6).
const (
	DefaultDailyAhead   = 3
	DefaultMonthlyAhead = 2
)

// Retention is a calendar length. A partition expires once its whole range lies
// further back than this. The zero value keeps partitions forever.
type Retention struct {
	Months int
	Days   int
}

// Partition names encode four-digit years. No managed partition needs a
// retention longer than that calendar range in either unit.
const (
	maxRetentionMonths = 10_000 * 12
	maxRetentionDays   = 10_000 * 366
)

func (r Retention) valid() bool {
	return r.Months >= 0 && r.Months <= maxRetentionMonths && r.Days >= 0 && r.Days <= maxRetentionDays
}

// cutoff returns the instant before which data is older than r. Months are
// subtracted first and stop at the end of a shorter month (31 March less one
// month is the last day of February, not early March), so that calendar
// overflow never shortens the retention.
func (r Retention) cutoff(now time.Time) time.Time {
	now = now.UTC()
	y, m, d := now.Date()
	first := time.Date(y, m-time.Month(r.Months), 1, 0, 0, 0, 0, time.UTC)
	d = min(d, first.AddDate(0, 1, -1).Day())
	hh, mm, ss := now.Clock()
	return time.Date(first.Year(), first.Month(), d-r.Days, hh, mm, ss, now.Nanosecond(), time.UTC)
}

// Partition is one time range of a parent. From is inclusive, To exclusive;
// both are midnight UTC.
type Partition struct {
	Parent string
	Name   string
	From   time.Time
	To     time.Time
}

func (s Strategy) layout() string {
	if s == Daily {
		return "20060102"
	}
	return "200601"
}

// partition returns the partition of parent that is offset periods after the
// one holding t. Periods are UTC calendar days or months, whatever the location
// of t: all sites share the same partitions.
func (s Strategy) partition(parent string, t time.Time, offset int) Partition {
	y, m, d := t.UTC().Date()
	var from, to time.Time
	if s == Daily {
		from = time.Date(y, m, d+offset, 0, 0, 0, 0, time.UTC)
		to = from.AddDate(0, 0, 1)
	} else {
		from = time.Date(y, m+time.Month(offset), 1, 0, 0, 0, 0, time.UTC)
		to = from.AddDate(0, 1, 0)
	}
	return Partition{Parent: parent, Name: parent + "_p" + from.Format(s.layout()), From: from, To: to}
}

// parse returns the partition a name of the form <parent>_p<date> stands for.
func (s Strategy) parse(parent, name string) (Partition, bool) {
	prefix := parent + "_p"
	if len(name) != len(prefix)+len(s.layout()) || name[:len(prefix)] != prefix {
		return Partition{}, false
	}
	t, err := time.ParseInLocation(s.layout(), name[len(prefix):], time.UTC)
	if err != nil {
		return Partition{}, false
	}
	return s.partition(parent, t, 0), true
}

const boundLayout = "2006-01-02 15:04:05-07"

// bound is the range clause of p, written exactly as pg_get_expr prints it for
// a timestamptz key with TimeZone UTC and DateStyle ISO.
func (p Partition) bound() string {
	return fmt.Sprintf("FOR VALUES FROM ('%s') TO ('%s')", p.From.Format(boundLayout), p.To.Format(boundLayout))
}
