package gosta

import (
	"strconv"
	"strings"
	"time"
)

// Scheduler.
type Scheduler struct {
	tasks []Task
}

// Task.
type Task struct {
	Name     string
	Cron     Cron
	Callback func()
}

func NewScheduler() *Scheduler { return &Scheduler{} }

// Schedule adds a task. cron 5-field.
func (s *Scheduler) Schedule(name, cron string, fn func()) {
	s.tasks = append(s.tasks, Task{Name: name, Cron: ParseCron(cron), Callback: fn})
}

func (s *Scheduler) EveryMinute(name string, fn func())      { s.Schedule(name, "* * * * *", fn) }
func (s *Scheduler) EveryFiveMinutes(name string, fn func()) { s.Schedule(name, "*/5 * * * *", fn) }
func (s *Scheduler) Hourly(name string, fn func())           { s.Schedule(name, "0 * * * *", fn) }
func (s *Scheduler) Daily(name string, fn func())            { s.Schedule(name, "0 0 * * *", fn) }
func (s *Scheduler) Weekly(name string, fn func())           { s.Schedule(name, "0 0 * * 0", fn) }
func (s *Scheduler) Monthly(name string, fn func())          { s.Schedule(name, "0 0 1 * *", fn) }

// DailyAt time "HH:MM".
func (s *Scheduler) DailyAt(name, timeStr string, fn func()) {
	parts := strings.Split(timeStr, ":")
	h := "0"
	m := "0"
	if len(parts) >= 1 {
		h = parts[0]
	}
	if len(parts) >= 2 {
		m = parts[1]
	}
	s.Schedule(name, m+" "+h+" * * *", fn)
}

// RunDue runs tasks due at `now`. Returns names.
func (s *Scheduler) RunDue(now time.Time) []string {
	var ran []string
	for _, t := range s.tasks {
		if t.Cron.Matches(now) {
			t.Callback()
			ran = append(ran, t.Name)
		}
	}
	return ran
}

// Run runs tasks due now.
func (s *Scheduler) Run() []string { return s.RunDue(time.Now()) }

// Tasks lists tasks.
func (s *Scheduler) Tasks() []Task { return s.tasks }

// Cron 5-field.
type Cron struct {
	Minute, Hour, DayOfMonth, Month, DayOfWeek []int
}

// ParseCron parses 5-field cron.
func ParseCron(expr string) Cron {
	f := strings.Fields(expr)
	get := func(i int) string {
		if i < len(f) {
			return f[i]
		}
		return "*"
	}
	return Cron{
		Minute:     parseCronField(get(0), 0, 59),
		Hour:       parseCronField(get(1), 0, 23),
		DayOfMonth: parseCronField(get(2), 1, 31),
		Month:      parseCronField(get(3), 1, 12),
		DayOfWeek:  parseCronField(get(4), 0, 6),
	}
}

func (c Cron) Matches(t time.Time) bool {
	min := t.Minute()
	hour := t.Hour()
	dom := t.Day()
	month := int(t.Month())
	dow := int(t.Weekday())
	return containsInt(c.Minute, min) && containsInt(c.Hour, hour) && containsInt(c.DayOfMonth, dom) && containsInt(c.Month, month) && containsInt(c.DayOfWeek, dow)
}

func parseCronField(field string, min, max int) []int {
	var out []int
	for _, part := range strings.Split(field, ",") {
		part = strings.TrimSpace(part)
		if part == "*" {
			for v := min; v <= max; v++ {
				out = append(out, v)
			}
			continue
		}
		step := 1
		rangePart := part
		if i := strings.Index(part, "/"); i >= 0 {
			rangePart = part[:i]
			if n, err := strconv.Atoi(part[i+1:]); err == nil && n > 0 {
				step = n
			}
		}
		start, end := min, max
		if rangePart == "*" {
		} else if i := strings.Index(rangePart, "-"); i >= 0 {
			start, _ = strconv.Atoi(rangePart[:i])
			end, _ = strconv.Atoi(rangePart[i+1:])
		} else {
			v, _ := strconv.Atoi(rangePart)
			start, end = v, v
		}
		for v := start; v <= end; v += step {
			out = append(out, v)
		}
	}
	return dedupInts(out)
}

func containsInt(s []int, v int) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
func dedupInts(s []int) []int {
	seen := map[int]bool{}
	var out []int
	for _, v := range s {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}
