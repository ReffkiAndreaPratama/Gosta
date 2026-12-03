package gosta

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Row is a database record.
type Row = map[string]any

// Database is a built-in JSON document store (memory or file).
type Database struct {
	mu     sync.RWMutex
	tables map[string][]Row
	path   string
}

// NewMemoryDatabase returns an in-memory DB.
func NewMemoryDatabase() *Database { return &Database{tables: map[string][]Row{}} }

// NewJSONDatabase returns a JSON-file-backed DB.
func NewJSONDatabase(path string) *Database {
	if dir := filepath.Dir(path); dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}
	d := &Database{tables: map[string][]Row{}, path: path}
	d.load()
	return d
}

func (d *Database) load() {
	if raw, err := os.ReadFile(d.path); err == nil {
		var m map[string][]Row
		if json.Unmarshal(raw, &m) == nil {
			d.tables = m
		}
	}
}

func (d *Database) persist() {
	if d.path == "" {
		return
	}
	if raw, err := json.MarshalIndent(d.tables, "", "  "); err == nil {
		_ = os.WriteFile(d.path, raw, 0o644)
	}
}

// CreateTable creates a table.
func (d *Database) CreateTable(name string) {
	d.mu.Lock()
	if _, ok := d.tables[name]; !ok {
		d.tables[name] = []Row{}
	}
	d.mu.Unlock()
	d.persist()
}

// DropTable drops a table.
func (d *Database) DropTable(name string) {
	d.mu.Lock()
	delete(d.tables, name)
	d.mu.Unlock()
	d.persist()
}

// HasTable reports existence.
func (d *Database) HasTable(name string) bool {
	d.mu.RLock()
	_, ok := d.tables[name]
	d.mu.RUnlock()
	return ok
}

// Tables lists tables.
func (d *Database) Tables() []string {
	d.mu.RLock()
	defer d.mu.RUnlock()
	var out []string
	for k := range d.tables {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Count returns row count.
func (d *Database) Count(name string) int {
	d.mu.RLock()
	n := len(d.tables[name])
	d.mu.RUnlock()
	return n
}

// TableRows returns a copy.
func (d *Database) TableRows(name string) []Row {
	d.mu.RLock()
	defer d.mu.RUnlock()
	src := d.tables[name]
	out := make([]Row, len(src))
	for i, r := range src {
		cp := Row{}
		for k, v := range r {
			cp[k] = v
		}
		out[i] = cp
	}
	return out
}

// Insert inserts a row; assigns numeric id if absent. Returns id.
func (d *Database) Insert(table string, row Row) any {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.tables == nil {
		d.tables = map[string][]Row{}
	}
	entries := d.tables[table]
	var id any
	if v, ok := row["id"]; !ok || v == nil {
		id = nextID(entries)
		row["id"] = id
	} else {
		id = row["id"]
	}
	d.tables[table] = append(entries, row)
	d.persistLocked()
	return id
}

func (d *Database) persistLocked() {
	if d.path == "" {
		return
	}
	if raw, err := json.MarshalIndent(d.tables, "", "  "); err == nil {
		_ = os.WriteFile(d.path, raw, 0o644)
	}
}

func nextID(entries []Row) int {
	max := 0
	for _, r := range entries {
		if n, ok := toInt(r["id"]); ok && int(n) > max {
			max = int(n)
		}
	}
	return max + 1
}

// UpdateWhere updates matching rows; returns count.
func (d *Database) UpdateWhere(table, key string, value any, changes Row) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	count := 0
	for _, row := range d.tables[table] {
		if valueEq(row[key], value) {
			for k, v := range changes {
				row[k] = v
			}
			count++
		}
	}
	if count > 0 {
		d.persistLocked()
	}
	return count
}

// DeleteWhere deletes matching rows; returns count.
func (d *Database) DeleteWhere(table, key string, value any) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	entries := d.tables[table]
	var out []Row
	for _, row := range entries {
		if !valueEq(row[key], value) {
			out = append(out, row)
		}
	}
	count := len(entries) - len(out)
	if count > 0 {
		d.tables[table] = out
		d.persistLocked()
	}
	return count
}

// SetTable replaces table contents.
func (d *Database) SetTable(table string, rows []Row) {
	d.mu.Lock()
	d.tables[table] = rows
	d.mu.Unlock()
	d.persist()
}

// Truncate clears a table.
func (d *Database) Truncate(table string) {
	d.mu.Lock()
	d.tables[table] = []Row{}
	d.mu.Unlock()
	d.persist()
}

// Table starts a query.
func (d *Database) Table(name string) *Query { return &Query{db: d, table: name} }

// global DB
var globalDBMu sync.RWMutex
var globalDB *Database

// SetGlobalDB sets the global DB.
func SetGlobalDB(db *Database) { globalDBMu.Lock(); globalDB = db; globalDBMu.Unlock() }

// DB returns the global DB.
func DB() *Database {
	globalDBMu.RLock()
	defer globalDBMu.RUnlock()
	if globalDB != nil {
		return globalDB
	}
	return NewMemoryDatabase()
}

// Table starts a query on the global DB.
func Table(name string) *Query { return DB().Table(name) }

// ---------- Query ----------

// Query is a query builder.
type Query struct {
	db       *Database
	table    string
	wheres   []where
	order    []orderBy
	limit    int
	hasLimit bool
	offset   int
	columns  []string
	distinct bool
}

type orderBy struct {
	col  string
	desc bool
}

type where struct {
	kind    string
	col     string
	val     any
	val2    any
	vals    []any
	subs    []where
	pattern string
}

func (q *Query) clone() *Query {
	c := *q
	c.wheres = append([]where{}, q.wheres...)
	c.order = append([]orderBy{}, q.order...)
	return &c
}

// Where adds an equality filter.
func (q *Query) Where(col string, val any) *Query {
	c := q.clone()
	c.wheres = append(c.wheres, where{kind: "eq", col: col, val: val})
	return c
}

// WhereEq alias.
func (q *Query) WhereEq(col string, val any) *Query { return q.Where(col, val) }

// WhereNe not equal.
func (q *Query) WhereNe(col string, val any) *Query {
	c := q.clone()
	c.wheres = append(c.wheres, where{kind: "ne", col: col, val: val})
	return c
}

// WhereGt >
func (q *Query) WhereGt(col string, val any) *Query {
	c := q.clone()
	c.wheres = append(c.wheres, where{kind: "gt", col: col, val: val})
	return c
}

// WhereGte >=
func (q *Query) WhereGte(col string, val any) *Query {
	c := q.clone()
	c.wheres = append(c.wheres, where{kind: "gte", col: col, val: val})
	return c
}

// WhereLt <
func (q *Query) WhereLt(col string, val any) *Query {
	c := q.clone()
	c.wheres = append(c.wheres, where{kind: "lt", col: col, val: val})
	return c
}

// WhereLte <=
func (q *Query) WhereLte(col string, val any) *Query {
	c := q.clone()
	c.wheres = append(c.wheres, where{kind: "lte", col: col, val: val})
	return c
}

// WhereLike SQL LIKE.
func (q *Query) WhereLike(col, pattern string) *Query {
	c := q.clone()
	c.wheres = append(c.wheres, where{kind: "like", col: col, pattern: pattern})
	return c
}

// WhereIn in.
func (q *Query) WhereIn(col string, vals []any) *Query {
	c := q.clone()
	c.wheres = append(c.wheres, where{kind: "in", col: col, vals: vals})
	return c
}

// WhereNotIn not in.
func (q *Query) WhereNotIn(col string, vals []any) *Query {
	c := q.clone()
	c.wheres = append(c.wheres, where{kind: "notin", col: col, vals: vals})
	return c
}

// WhereNull null.
func (q *Query) WhereNull(col string) *Query {
	c := q.clone()
	c.wheres = append(c.wheres, where{kind: "null", col: col})
	return c
}

// WhereNotNull not null.
func (q *Query) WhereNotNull(col string) *Query {
	c := q.clone()
	c.wheres = append(c.wheres, where{kind: "notnull", col: col})
	return c
}

// WhereBetween between.
func (q *Query) WhereBetween(col string, lo, hi any) *Query {
	c := q.clone()
	c.wheres = append(c.wheres, where{kind: "between", col: col, val: lo, val2: hi})
	return c
}

// OrWhere adds an OR equality.
func (q *Query) OrWhere(col string, val any) *Query {
	c := q.clone()
	c.wheres = append(c.wheres, where{kind: "or", subs: []where{{kind: "eq", col: col, val: val}}})
	return c
}

// OrderBy orders. order "asc"/"desc".
func (q *Query) OrderBy(col, order string) *Query {
	c := q.clone()
	c.order = append(c.order, orderBy{col: col, desc: strings.EqualFold(order, "desc")})
	return c
}

// OrderByAsc.
func (q *Query) OrderByAsc(col string) *Query { return q.OrderBy(col, "asc") }

// OrderByDesc.
func (q *Query) OrderByDesc(col string) *Query { return q.OrderBy(col, "desc") }

// Latest order desc by col.
func (q *Query) Latest(col string) *Query { return q.OrderBy(col, "desc") }

// Oldest order asc by col.
func (q *Query) Oldest(col string) *Query { return q.OrderBy(col, "asc") }

// Limit.
func (q *Query) Limit(n int) *Query { c := q.clone(); c.limit = n; c.hasLimit = true; return c }

// Take alias.
func (q *Query) Take(n int) *Query { return q.Limit(n) }

// Offset.
func (q *Query) Offset(n int) *Query { c := q.clone(); c.offset = n; return c }

// Skip alias.
func (q *Query) Skip(n int) *Query { return q.Offset(n) }

// Select columns.
func (q *Query) Select(cols ...string) *Query { c := q.clone(); c.columns = cols; return c }

// Distinct.
func (q *Query) Distinct() *Query { c := q.clone(); c.distinct = true; return c }

func (q *Query) apply() []Row {
	rows := q.db.TableRows(q.table)
	var out []Row
	for _, row := range rows {
		if matchAll(row, q.wheres) {
			out = append(out, row)
		}
	}
	// ordering (stable, reverse applied)
	for i := len(q.order) - 1; i >= 0; i-- {
		o := q.order[i]
		sort.SliceStable(out, func(a, b int) bool {
			cmp := cmpValues(out[a][o.col], out[b][o.col])
			if o.desc {
				return cmp > 0
			}
			return cmp < 0
		})
	}
	if q.distinct {
		seen := map[string]bool{}
		var dedup []Row
		for _, r := range out {
			k, _ := json.Marshal(r)
			if !seen[string(k)] {
				seen[string(k)] = true
				dedup = append(dedup, r)
			}
		}
		out = dedup
	}
	// offset
	if q.offset > 0 {
		if q.offset >= len(out) {
			out = nil
		} else {
			out = out[q.offset:]
		}
	}
	if q.hasLimit && q.limit >= 0 && len(out) > q.limit {
		out = out[:q.limit]
	}
	// projection
	if len(q.columns) > 0 {
		var proj []Row
		for _, r := range out {
			nr := Row{}
			for _, c := range q.columns {
				if v, ok := r[c]; ok {
					nr[c] = v
				}
			}
			proj = append(proj, nr)
		}
		out = proj
	}
	return out
}

// Get returns all matching rows.
func (q *Query) Get() []Row { return q.apply() }

// First returns first matching row.
func (q *Query) First() (Row, bool) {
	rows := q.Limit(1).apply()
	if len(rows) == 0 {
		return nil, false
	}
	return rows[0], true
}

// Find finds by primary key `id`.
func (q *Query) Find(id any) (Row, bool) { return q.Where("id", id).First() }

// Count.
func (q *Query) Count() int { return len(q.apply()) }

// Exists.
func (q *Query) Exists() bool { _, ok := q.First(); return ok }

// Pluck a column.
func (q *Query) Pluck(col string) []any {
	var out []any
	for _, r := range q.apply() {
		if v, ok := r[col]; ok {
			out = append(out, v)
		}
	}
	return out
}

// Sum a numeric column.
func (q *Query) Sum(col string) float64 {
	var s float64
	for _, r := range q.apply() {
		if v, ok := toFloat(r[col]); ok {
			s += v
		}
	}
	return s
}

// Avg a numeric column.
func (q *Query) Avg(col string) float64 {
	var s float64
	var n int
	for _, r := range q.apply() {
		if v, ok := toFloat(r[col]); ok {
			s += v
			n++
		}
	}
	if n == 0 {
		return 0
	}
	return s / float64(n)
}

// Paginate returns a page. total in Paginator.
func (q *Query) Paginate(perPage, page int) Paginator {
	if perPage < 1 {
		perPage = 1
	}
	if page < 1 {
		page = 1
	}
	// total without limit/offset
	base := q.clone()
	base.hasLimit = false
	base.offset = 0
	total := len(base.apply())
	items := q.Offset((page - 1) * perPage).Limit(perPage).apply()
	last := (total + perPage - 1) / perPage
	return Paginator{Data: items, Total: total, PerPage: perPage, CurrentPage: page, LastPage: last}
}

// Paginator is a page of results.
type Paginator struct {
	Data        []Row `json:"data"`
	Total       int   `json:"total"`
	PerPage     int   `json:"per_page"`
	CurrentPage int   `json:"current_page"`
	LastPage    int   `json:"last_page"`
}

// Insert inserts a row into this table.
func (q *Query) Insert(row Row) any { return q.db.Insert(q.table, row) }

// Update updates matching rows.
func (q *Query) Update(changes Row) int {
	rows := q.apply()
	count := 0
	for _, r := range rows {
		if id, ok := r["id"]; ok {
			count += q.db.UpdateWhere(q.table, "id", id, changes)
		}
	}
	return count
}

// Delete deletes matching rows.
func (q *Query) Delete() int {
	rows := q.apply()
	count := 0
	for _, r := range rows {
		if id, ok := r["id"]; ok {
			count += q.db.DeleteWhere(q.table, "id", id)
		}
	}
	return count
}

// ToSQL returns generated SQL (inspection; query executes on the JSON store).
func (q *Query) ToSQL() string {
	cols := "*"
	if len(q.columns) > 0 {
		cols = strings.Join(q.columns, ", ")
	}
	s := "SELECT "
	if q.distinct {
		s += "DISTINCT "
	}
	s += cols + " FROM " + q.table
	var conds []string
	for _, w := range q.wheres {
		conds = append(conds, whereSQL(w))
	}
	if len(conds) > 0 {
		s += " WHERE " + strings.Join(conds, " AND ")
	}
	if len(q.order) > 0 {
		var ob []string
		for _, o := range q.order {
			dir := "ASC"
			if o.desc {
				dir = "DESC"
			}
			ob = append(ob, o.col+" "+dir)
		}
		s += " ORDER BY " + strings.Join(ob, ", ")
	}
	if q.hasLimit {
		s += " LIMIT " + strconv.Itoa(q.limit)
	}
	if q.offset > 0 {
		s += " OFFSET " + strconv.Itoa(q.offset)
	}
	return s
}

func whereSQL(w where) string {
	switch w.kind {
	case "eq":
		return w.col + " = " + sqlVal(w.val)
	case "ne":
		return w.col + " != " + sqlVal(w.val)
	case "gt":
		return w.col + " > " + sqlVal(w.val)
	case "gte":
		return w.col + " >= " + sqlVal(w.val)
	case "lt":
		return w.col + " < " + sqlVal(w.val)
	case "lte":
		return w.col + " <= " + sqlVal(w.val)
	case "like":
		return w.col + " LIKE " + sqlVal(w.pattern)
	case "in":
		var vals []string
		for _, v := range w.vals {
			vals = append(vals, sqlVal(v))
		}
		return w.col + " IN (" + strings.Join(vals, ", ") + ")"
	case "notin":
		var vals []string
		for _, v := range w.vals {
			vals = append(vals, sqlVal(v))
		}
		return w.col + " NOT IN (" + strings.Join(vals, ", ") + ")"
	case "null":
		return w.col + " IS NULL"
	case "notnull":
		return w.col + " IS NOT NULL"
	case "between":
		return w.col + " BETWEEN " + sqlVal(w.val) + " AND " + sqlVal(w.val2)
	case "or":
		var subs []string
		for _, s := range w.subs {
			subs = append(subs, whereSQL(s))
		}
		return "(" + strings.Join(subs, " OR ") + ")"
	}
	return "1=1"
}

func sqlVal(v any) string {
	if v == nil {
		return "NULL"
	}
	switch t := v.(type) {
	case string:
		return "'" + strings.ReplaceAll(t, "'", "''") + "'"
	case bool:
		if t {
			return "1"
		}
		return "0"
	default:
		if f, ok := toFloat(v); ok {
			return strconv.FormatFloat(f, 'f', -1, 64)
		}
		return "'" + toStr(v) + "'"
	}
}

func matchAll(row Row, wheres []where) bool {
	var ors []where
	nonOr := true
	for _, w := range wheres {
		if w.kind == "or" {
			ors = append(ors, w.subs...)
			continue
		}
		if !matchWhere(row, w) {
			nonOr = false
		}
	}
	if nonOr {
		return true
	}
	// allow OR conditions to rescue (basic `where(...).orWhere(...)` semantics)
	for _, w := range ors {
		if matchWhere(row, w) {
			return true
		}
	}
	return false
}

func matchWhere(row Row, w where) bool {
	v := row[w.col]
	switch w.kind {
	case "eq":
		return valueEq(v, w.val)
	case "ne":
		return !valueEq(v, w.val)
	case "gt":
		return cmpValues(v, w.val) > 0
	case "gte":
		return cmpValues(v, w.val) >= 0
	case "lt":
		return cmpValues(v, w.val) < 0
	case "lte":
		return cmpValues(v, w.val) <= 0
	case "like":
		return likeMatch(v, w.pattern)
	case "in":
		for _, x := range w.vals {
			if valueEq(v, x) {
				return true
			}
		}
		return false
	case "notin":
		for _, x := range w.vals {
			if valueEq(v, x) {
				return false
			}
		}
		return true
	case "null":
		return v == nil
	case "notnull":
		return v != nil
	case "between":
		return cmpValues(v, w.val) >= 0 && cmpValues(v, w.val2) <= 0
	}
	return false
}

func valueEq(a, b any) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if a == b {
		return true
	}
	fa, oka := toFloat(a)
	fb, okb := toFloat(b)
	if oka && okb {
		return fa == fb
	}
	// number vs numeric string
	if sa, ok := a.(string); ok {
		if fb, ok := toFloat(b); ok {
			if fa, err := strconv.ParseFloat(sa, 64); err == nil {
				return fa == fb
			}
		}
	}
	if sb, ok := b.(string); ok {
		if fa, ok := toFloat(a); ok {
			if fb, err := strconv.ParseFloat(sb, 64); err == nil {
				return fa == fb
			}
		}
	}
	sa, _ := json.Marshal(a)
	sb, _ := json.Marshal(b)
	return string(sa) == string(sb)
}

func cmpValues(a, b any) int {
	if fa, ok := toFloat(a); ok {
		if fb, ok := toFloat(b); ok {
			if fa < fb {
				return -1
			}
			if fa > fb {
				return 1
			}
			return 0
		}
	}
	sa := toStr(a)
	sb := toStr(b)
	if sa < sb {
		return -1
	}
	if sa > sb {
		return 1
	}
	return 0
}

func toFloat(v any) (float64, bool) {
	switch t := v.(type) {
	case int:
		return float64(t), true
	case int64:
		return float64(t), true
	case float64:
		return t, true
	case float32:
		return float64(t), true
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(t, 64)
		return f, err == nil
	}
	return 0, false
}

func toInt(v any) (int64, bool) {
	switch t := v.(type) {
	case int:
		return int64(t), true
	case int64:
		return t, true
	case float64:
		return int64(t), true
	case string:
		n, err := strconv.ParseInt(t, 10, 64)
		return n, err == nil
	}
	return 0, false
}

func toStr(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case nil:
		return ""
	default:
		b, _ := json.Marshal(v)
		return string(b)
	}
}

func likeMatch(v any, pattern string) bool {
	s := strings.ToLower(toStr(v))
	p := strings.ToLower(pattern)
	return likeRec(s, p)
}

func likeRec(s, p string) bool {
	if p == "" {
		return s == ""
	}
	if p[0] == '%' {
		i := 1
		for i < len(p) && p[i] == '%' {
			i++
		}
		for skip := 0; skip <= len(s); skip++ {
			if likeRec(s[skip:], p[i:]) {
				return true
			}
		}
		return false
	}
	if s == "" {
		return false
	}
	if p[0] == '_' || p[0] == s[0] {
		return likeRec(s[1:], p[1:])
	}
	return false
}

// Decode maps a Row into a struct (JSON round-trip).
func Decode(row Row, out any) error {
	raw, _ := json.Marshal(row)
	return json.Unmarshal(raw, out)
}

// EncodeRow converts a struct to a Row.
func EncodeRow(v any) Row {
	raw, _ := json.Marshal(v)
	var r Row
	_ = json.Unmarshal(raw, &r)
	return r
}
