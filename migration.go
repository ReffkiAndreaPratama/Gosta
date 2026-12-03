package gosta

import "sort"

// Migration is a reversible schema change.
type Migration interface {
	Name() string
	Up(db *Database)
	Down(db *Database)
}

// FuncMigration is a closure migration.
type FuncMigration struct {
	name string
	up   func(*Database)
	down func(*Database)
}

func (m FuncMigration) Name() string      { return m.name }
func (m FuncMigration) Up(db *Database)   { m.up(db) }
func (m FuncMigration) Down(db *Database) { m.down(db) }

// NewMigration creates a closure migration.
func NewMigration(name string, up func(*Database), down func(*Database)) Migration {
	return FuncMigration{name: name, up: up, down: down}
}

const migrationsTable = "migrations"

// Migrator runs migrations.
type Migrator struct {
	db         *Database
	migrations []Migration
}

// NewMigrator returns a migrator.
func NewMigrator(db *Database) *Migrator { return &Migrator{db: db} }

// Register adds a migration.
func (m *Migrator) Register(mig Migration) *Migrator {
	m.migrations = append(m.migrations, mig)
	return m
}

func (m *Migrator) ensureTable() { m.db.CreateTable(migrationsTable) }

func (m *Migrator) applied() []string {
	m.ensureTable()
	var out []string
	for _, r := range m.db.TableRows(migrationsTable) {
		if name, ok := r["migration"].(string); ok {
			out = append(out, name)
		}
	}
	return out
}

func (m *Migrator) nextBatch() int {
	m.ensureTable()
	max := 0
	for _, r := range m.db.TableRows(migrationsTable) {
		if n, ok := toInt(r["batch"]); ok && int(n) > max {
			max = int(n)
		}
	}
	return max + 1
}

func (m *Migrator) record(name string, batch int) {
	m.db.Insert(migrationsTable, Row{"migration": name, "batch": batch})
}

// Migrate runs pending migrations. Returns names applied.
func (m *Migrator) Migrate() []string {
	m.ensureTable()
	applied := m.applied()
	batch := m.nextBatch()
	var ran []string
	for _, mig := range m.migrations {
		if contains(applied, mig.Name()) {
			continue
		}
		mig.Up(m.db)
		m.record(mig.Name(), batch)
		ran = append(ran, mig.Name())
	}
	return ran
}

// Rollback rolls back last batch. Returns names rolled back.
func (m *Migrator) Rollback() []string {
	m.ensureTable()
	rows := m.db.TableRows(migrationsTable)
	lastBatch := 0
	for _, r := range rows {
		if n, ok := toInt(r["batch"]); ok && int(n) > lastBatch {
			lastBatch = int(n)
		}
	}
	var names []string
	for _, r := range rows {
		if n, _ := toInt(r["batch"]); int(n) == lastBatch {
			if name, ok := r["migration"].(string); ok {
				names = append(names, name)
			}
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	var rolled []string
	for _, name := range names {
		for _, mig := range m.migrations {
			if mig.Name() == name {
				mig.Down(m.db)
			}
		}
		m.db.DeleteWhere(migrationsTable, "migration", name)
		rolled = append(rolled, name)
	}
	return rolled
}

// Fresh drops all + re-migrate.
func (m *Migrator) Fresh() []string {
	for _, t := range m.db.Tables() {
		m.db.DropTable(t)
	}
	m.ensureTable()
	return m.Migrate()
}

// Applied lists applied.
func (m *Migrator) Applied() []string { return m.applied() }

// Pending lists pending.
func (m *Migrator) Pending() []string {
	applied := m.applied()
	var out []string
	for _, mig := range m.migrations {
		if !contains(applied, mig.Name()) {
			out = append(out, mig.Name())
		}
	}
	return out
}

// Seeder runs seeding.
type Seeder interface {
	Run(db *Database)
}

// FuncSeeder is a closure seeder.
type FuncSeeder struct{ fn func(*Database) }

func (s FuncSeeder) Run(db *Database) { s.fn(db) }

// NewSeeder creates a closure seeder.
func NewSeeder(fn func(*Database)) Seeder { return FuncSeeder{fn: fn} }

// Seed runs seeders.
func Seed(db *Database, seeders []Seeder) int {
	for _, s := range seeders {
		s.Run(db)
	}
	return len(seeders)
}
