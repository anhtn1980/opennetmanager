package partman

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
	"time"
	_ "time/tzdata" // site timezones on hosts without a zone database

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/anhtn1980/opennetmanager/internal/platform/metrics"
)

func utc(y int, m time.Month, d, hh int) time.Time { return time.Date(y, m, d, hh, 0, 0, 0, time.UTC) }

func site(t *testing.T, zone string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func names(parts []Partition) []string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		out = append(out, p.Name)
	}
	return out
}

func TestExpectedPartitions(t *testing.T) {
	berlin, auckland, santiago := site(t, "Europe/Berlin"), site(t, "Pacific/Auckland"), site(t, "America/Santiago")
	tests := []struct {
		name     string
		strategy Strategy
		now      time.Time
		want     string
	}{
		{"daily month end", Daily, utc(2027, 1, 30, 12), "20270130 20270131 20270201 20270202"},
		{"daily leap day", Daily, utc(2028, 2, 27, 23), "20280227 20280228 20280229 20280301"},
		{"daily no leap day", Daily, utc(2027, 2, 27, 0), "20270227 20270228 20270301 20270302"},
		{"daily year end", Daily, utc(2027, 12, 30, 0), "20271230 20271231 20280101 20280102"},
		{"monthly from the 31st", Monthly, utc(2027, 1, 31, 23), "202701 202702 202703"},
		{"monthly year end", Monthly, utc(2027, 12, 31, 23), "202712 202801 202802"},
		// 00:30 on the 29th in Berlin, after the spring change, is still the 28th in UTC.
		{"after DST start", Daily, time.Date(2027, 3, 29, 0, 30, 0, 0, berlin), "20270328 20270329 20270330 20270331"},
		{"DST end, repeated hour", Daily, time.Date(2027, 10, 31, 2, 30, 0, 0, berlin), "20271031 20271101 20271102 20271103"},
		{"site ahead of UTC at month start", Monthly, time.Date(2027, 4, 1, 9, 0, 0, 0, auckland), "202703 202704 202705"},
		{"site behind UTC at month end", Monthly, time.Date(2027, 3, 31, 23, 0, 0, 0, santiago), "202704 202705 202706"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := parent{name: "x", strategy: tc.strategy, ahead: DefaultDailyAhead}
			if tc.strategy == Monthly {
				p.ahead = DefaultMonthlyAhead
			}
			parts := p.expected(tc.now)
			want := "x_p" + strings.ReplaceAll(tc.want, " ", " x_p")
			if got := strings.Join(names(parts), " "); got != want {
				t.Fatalf("got %s, want %s", got, want)
			}
			for i, part := range parts {
				if part.From.Location() != time.UTC || part.From.Hour() != 0 {
					t.Errorf("%s starts at %s, not at midnight UTC", part.Name, part.From)
				}
				if i > 0 && !parts[i-1].To.Equal(part.From) {
					t.Errorf("gap or overlap before %s", part.Name)
				}
				if got, ok := tc.strategy.parse("x", part.Name); !ok || got != part {
					t.Errorf("parse(%s) = %+v, %v", part.Name, got, ok)
				}
			}
		})
	}
}

func TestParseIgnoresOtherNames(t *testing.T) {
	for _, name := range []string{"x", "x_p2027", "x_p202713", "x_p20270101", "x_p202701_old", "y_p202701", "x_q202701"} {
		if _, ok := Monthly.parse("x", name); ok {
			t.Errorf("monthly accepted %q", name)
		}
	}
	for _, name := range []string{"x_p202701", "x_p20270229", "x_p2027010a"} {
		if _, ok := Daily.parse("x", name); ok {
			t.Errorf("daily accepted %q", name)
		}
	}
}

func TestBound(t *testing.T) {
	want := "FOR VALUES FROM ('2028-02-29 00:00:00+00') TO ('2028-03-01 00:00:00+00')"
	if got := Daily.partition("x", utc(2028, 2, 29, 5), 0).bound(); got != want {
		t.Fatalf("got %s", got)
	}
}

func TestRetention(t *testing.T) {
	tests := []struct {
		name      string
		now       time.Time
		retention Retention
		want      time.Time
	}{
		{"days over leap day", utc(2028, 3, 1, 6), Retention{Days: 1}, utc(2028, 2, 29, 6)},
		{"month from a longer month", utc(2027, 3, 31, 6), Retention{Months: 13}, utc(2026, 2, 28, 6)},
		{"month into a leap February", utc(2028, 3, 30, 0), Retention{Months: 1}, utc(2028, 2, 29, 0)},
		{"months over a year", utc(2027, 1, 15, 0), Retention{Months: 13}, utc(2025, 12, 15, 0)},
		{"months and days", utc(2027, 5, 31, 0), Retention{Months: 1, Days: 1}, utc(2027, 4, 29, 0)},
		{"site time", time.Date(2027, 3, 29, 0, 30, 0, 0, site(t, "Europe/Berlin")), Retention{Days: 1}, time.Date(2027, 3, 27, 22, 30, 0, 0, time.UTC)},
	}
	for _, tc := range tests {
		if got := tc.retention.cutoff(tc.now); !got.Equal(tc.want) {
			t.Errorf("%s: got %s, want %s", tc.name, got, tc.want)
		}
	}
}

func TestExpired(t *testing.T) {
	p := parent{name: "x", strategy: Monthly, retention: Retention{Months: 13}}
	feb := Monthly.partition("x", utc(2026, 2, 1, 0), 0)
	for _, tc := range []struct {
		now  time.Time
		want bool
	}{
		{utc(2027, 3, 31, 23), false}, // 28 February 2026 is exactly 13 months old
		{utc(2027, 4, 1, 0), true},
		{utc(2026, 2, 10, 0), false},
		{utc(2020, 1, 1, 0), false},
	} {
		if got := p.expired(feb, tc.now); got != tc.want {
			t.Errorf("at %s: expired = %v", tc.now, got)
		}
	}
	p.retention = Retention{}
	if p.expired(feb, utc(2100, 1, 1, 0)) {
		t.Error("the zero retention expired a partition")
	}
}

// unreachable returns a manager whose pool never connects.
func unreachable(t *testing.T) *Manager {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), "postgres://nobody@127.0.0.1:1/none?connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	reg, err := metrics.New()
	if err != nil {
		t.Fatal(err)
	}
	m, err := New(pool, reg)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestRegister(t *testing.T) {
	m := unreachable(t)
	if err := m.Register("audit_record", Monthly, 0, Retention{Months: 13}, nil); err != nil {
		t.Fatal(err)
	}
	if err := m.Register("observation", Daily, 0, Retention{Days: 14}, nil); err != nil {
		t.Fatal(err)
	}
	if got := []int{m.registered()[0].ahead, m.registered()[1].ahead}; !slices.Equal(got, []int{2, 3}) {
		t.Errorf("default ahead = %v", got)
	}
	long := strings.Repeat("a", 55) // plus _pYYYYMMDD: 65 bytes
	for name, err := range map[string]error{
		"duplicate":   m.Register("audit_record", Monthly, 0, Retention{}, nil),
		"strategy":    m.Register("a", Strategy(0), 0, Retention{}, nil),
		"ahead":       m.Register("b", Daily, -1, Retention{}, nil),
		"retention":   m.Register("c", Daily, 0, Retention{Days: -1}, nil),
		"huge months": m.Register("months", Monthly, 0, Retention{Months: math.MaxInt}, nil),
		"huge days":   m.Register("days", Daily, 0, Retention{Days: math.MaxInt}, nil),
		"qualified":   m.Register("onm.d", Daily, 0, Retention{}, nil),
		"injection":   m.Register(`e"; DROP TABLE x; --`, Daily, 0, Retention{}, nil),
		"upper case":  m.Register("Audit", Daily, 0, Retention{}, nil),
		"name length": m.Register(long, Daily, 0, Retention{}, nil),
	} {
		if err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := m.Register(long, Monthly, 0, Retention{}, nil); err != nil {
		t.Errorf("a name that fits with a monthly suffix: %v", err)
	}
}

func TestDropRefusesUnexpired(t *testing.T) {
	m := unreachable(t)
	p := parent{name: "x", strategy: Daily, retention: Retention{Days: 7}}
	now := utc(2027, 5, 20, 12)
	for _, offset := range []int{3, 0, -1, -7} {
		// The refusal comes before any connection is made.
		if err := m.drop(context.Background(), p, p.strategy.partition("x", now, offset), now); !errors.Is(err, ErrNotExpired) {
			t.Errorf("offset %d: %v", offset, err)
		}
	}
	p.retention = Retention{Months: math.MaxInt}
	for _, offset := range []int{0, 1} {
		if err := m.drop(context.Background(), p, p.strategy.partition("x", now, offset), now); !errors.Is(err, ErrNotExpired) {
			t.Errorf("overflow, offset %d: %v", offset, err)
		}
	}
}
