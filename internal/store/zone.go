package store

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	_ "time/tzdata" // IANA zones on systems without a zoneinfo database
)

// Every date, month and hour wd2law derives (today, due/overdue, burndown,
// daily usage, monthly log files) is computed in the project's time zone, not
// in each collaborator's local zone, so the same moment means the same day
// for everyone. The zone is project.yaml `timezone`; older projects without
// one use the offset of their created_at.
var zone = time.Local

// Zone is the time zone of the open project.
func Zone() *time.Location { return zone }

// SetZone sets the project time zone.
func SetZone(l *time.Location) {
	if l != nil {
		zone = l
	}
}

// LoadZone resolves a project's time zone: an IANA name ("Asia/Shanghai"),
// "UTC" or an offset ("+08:00"); empty falls back to createdAt's offset.
func LoadZone(name, createdAt string) (*time.Location, error) {
	switch {
	case name == "":
		if t, err := time.Parse(time.RFC3339, createdAt); err == nil {
			_, off := t.Zone()
			return fixedZone(off), nil
		}
		return time.Local, nil
	case name == "UTC" || name == "Z":
		return time.UTC, nil
	case name[0] == '+' || name[0] == '-':
		t, err := time.Parse("-07:00", name)
		if err != nil {
			return nil, fmt.Errorf("bad time zone offset %q (want e.g. +08:00)", name)
		}
		_, off := t.Zone()
		return fixedZone(off), nil
	}
	l, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("unknown time zone %q (want an IANA name like Asia/Shanghai, or an offset like +08:00)", name)
	}
	return l, nil
}

func fixedZone(off int) *time.Location {
	if off == 0 {
		return time.UTC
	}
	return time.FixedZone(time.Unix(0, 0).In(time.FixedZone("", off)).Format("-07:00"), off)
}

// ZoneName names t's zone for project.yaml: the IANA name when known, else the offset.
func ZoneName(t time.Time) string {
	l := t.Location()
	if l == time.UTC {
		return "UTC"
	}
	if l == time.Local {
		if n := localIANA(); n != "" {
			return n
		}
	} else if n := l.String(); strings.Contains(n, "/") {
		return n
	}
	return t.Format("-07:00")
}

func localIANA() string {
	if tz := strings.TrimPrefix(os.Getenv("TZ"), ":"); tz != "" {
		if _, err := time.LoadLocation(tz); err == nil && tz != "Local" {
			return tz
		}
	}
	if p, err := filepath.EvalSymlinks("/etc/localtime"); err == nil {
		if i := strings.Index(p, "zoneinfo/"); i >= 0 {
			if n := p[i+len("zoneinfo/"):]; n != "" {
				if _, err := time.LoadLocation(n); err == nil {
					return n
				}
			}
		}
	}
	return ""
}
