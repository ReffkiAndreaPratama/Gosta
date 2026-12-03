package gosta

// Column describes a table column.
type Column struct {
	Name          string
	Type          string
	IsNullable    bool
	DefaultValue  string
	AutoIncrement bool
	IsPrimary     bool
	IsUnique      bool
	IsIndex       bool
}

// Blueprint builds a table.
type Blueprint struct {
	Table   string
	Columns []Column
	sql     []string
}

// ID adds an auto-increment integer primary key `id`.
func (b *Blueprint) ID() *Column { return b.Increments("id") }

// Increments adds auto-increment primary.
func (b *Blueprint) Increments(name string) *Column {
	b.Columns = append(b.Columns, Column{Name: name, Type: "INTEGER", IsPrimary: true, AutoIncrement: true})
	return &b.Columns[len(b.Columns)-1]
}

func (b *Blueprint) add(name, typ string) *Column {
	b.Columns = append(b.Columns, Column{Name: name, Type: typ})
	return &b.Columns[len(b.Columns)-1]
}

// String adds VARCHAR.
func (b *Blueprint) String(name string) *Column { return b.add(name, "VARCHAR") }

// Text adds TEXT.
func (b *Blueprint) Text(name string) *Column { return b.add(name, "TEXT") }

// LongText adds TEXT.
func (b *Blueprint) LongText(name string) *Column { return b.add(name, "TEXT") }

// Integer adds INTEGER.
func (b *Blueprint) Integer(name string) *Column { return b.add(name, "INTEGER") }

// BigInteger adds BIGINT.
func (b *Blueprint) BigInteger(name string) *Column { return b.add(name, "BIGINT") }

// Float adds FLOAT.
func (b *Blueprint) Float(name string) *Column { return b.add(name, "FLOAT") }

// Double adds DOUBLE.
func (b *Blueprint) Double(name string) *Column { return b.add(name, "DOUBLE") }

// Boolean adds BOOLEAN.
func (b *Blueprint) Boolean(name string) *Column { return b.add(name, "BOOLEAN") }

// Date adds DATE.
func (b *Blueprint) Date(name string) *Column { return b.add(name, "DATE") }

// DateTime adds DATETIME.
func (b *Blueprint) DateTime(name string) *Column { return b.add(name, "DATETIME") }

// Timestamp adds TIMESTAMP.
func (b *Blueprint) Timestamp(name string) *Column { return b.add(name, "TIMESTAMP") }

// Time adds TIME.
func (b *Blueprint) Time(name string) *Column { return b.add(name, "TIME") }

// JSON adds JSON.
func (b *Blueprint) JSON(name string) *Column { return b.add(name, "JSON") }

// Binary adds BLOB.
func (b *Blueprint) Binary(name string) *Column { return b.add(name, "BLOB") }

// UUID adds VARCHAR.
func (b *Blueprint) UUID(name string) *Column { return b.add(name, "VARCHAR") }

// Nullable makes the column nullable.
func (c *Column) Nullable() *Column { c.IsNullable = true; return c }

// Default sets a default.
func (c *Column) Default(v string) *Column { c.DefaultValue = v; return c }

// Unique makes unique.
func (c *Column) Unique() *Column { c.IsUnique = true; return c }

// Index adds index.
func (c *Column) Index() *Column { c.IsIndex = true; return c }

// Primary makes primary.
func (c *Column) Primary() *Column { c.IsPrimary = true; return c }

// Timestamps adds created_at + updated_at nullable.
func (b *Blueprint) Timestamps() {
	b.Timestamp("created_at").Nullable()
	b.Timestamp("updated_at").Nullable()
}

// SoftDeletes adds nullable deleted_at.
func (b *Blueprint) SoftDeletes() { b.Timestamp("deleted_at").Nullable() }

// RememberToken adds nullable remember_token.
func (b *Blueprint) RememberToken() { b.String("remember_token").Nullable() }

// CreateSQL generates CREATE TABLE.
func (b *Blueprint) CreateSQL() string {
	var cols []string
	for _, c := range b.Columns {
		def := c.Name + " " + c.Type
		if c.IsPrimary {
			def += " PRIMARY KEY"
		}
		if c.AutoIncrement {
			def += " AUTOINCREMENT"
		}
		if !c.IsNullable && !c.IsPrimary {
			def += " NOT NULL"
		}
		if c.IsUnique {
			def += " UNIQUE"
		}
		if c.DefaultValue != "" {
			def += " DEFAULT " + c.DefaultValue
		}
		cols = append(cols, def)
	}
	s := "CREATE TABLE IF NOT EXISTS " + b.Table + " ("
	for i, c := range cols {
		if i > 0 {
			s += ", "
		}
		s += c
	}
	s += ")"
	return s
}

// Schema creates/drops tables.
type Schema struct{}

// Create creates a table.
func (Schema) Create(db *Database, name string, fn func(*Blueprint)) {
	bp := &Blueprint{Table: name}
	fn(bp)
	db.CreateTable(name)
}

// CreateSQL returns generated SQL without executing.
func (Schema) CreateSQL(name string, fn func(*Blueprint)) string {
	bp := &Blueprint{Table: name}
	fn(bp)
	return bp.CreateSQL()
}

// Drop drops a table.
func (Schema) Drop(db *Database, name string) { db.DropTable(name) }

// DropIfExists drops if exists.
func (Schema) DropIfExists(db *Database, name string) { db.DropTable(name) }

// HasTable reports existence.
func (Schema) HasTable(db *Database, name string) bool { return db.HasTable(name) }

// Rename renames a table.
func (Schema) Rename(db *Database, from, to string) {
	rows := db.TableRows(from)
	db.DropTable(from)
	db.SetTable(to, rows)
}
