package gosta

// ORM relations (`hasOne`, `hasMany`, `belongsTo`, `belongsToMany`).

// HasMany returns child rows in `table` where `foreignKey == value`.
func HasMany(db *Database, table, foreignKey string, value any) []Row {
	return db.Table(table).Where(foreignKey, value).Get()
}

// HasOne returns first child where `foreignKey == value`.
func HasOne(db *Database, table, foreignKey string, value any) (Row, bool) {
	return db.Table(table).Where(foreignKey, value).First()
}

// BelongsTo returns parent row in `table` where `parentKey == child[foreignKey]`.
func BelongsTo(db *Database, table, parentKey string, child Row, foreignKey string) (Row, bool) {
	fk, ok := child[foreignKey]
	if !ok || fk == nil {
		return nil, false
	}
	return db.Table(table).Where(parentKey, fk).First()
}

// BelongsToMany returns related rows via a pivot table.
func BelongsToMany(db *Database, table, pivot, parentKey, childKey string, parentValue any) []Row {
	var childIDs []any
	for _, r := range db.TableRows(pivot) {
		if valueEq(r[parentKey], parentValue) {
			if v, ok := r[childKey]; ok {
				childIDs = append(childIDs, v)
			}
		}
	}
	var out []Row
	for _, id := range childIDs {
		if r, ok := db.Table(table).Where("id", id).First(); ok {
			out = append(out, r)
		}
	}
	return out
}

// Attach adds a pivot row.
func Attach(db *Database, pivot, aCol string, aVal any, bCol string, bVal any) {
	db.Insert(pivot, Row{aCol: aVal, bCol: bVal})
}

// Detach removes pivot rows matching.
func Detach(db *Database, pivot, aCol string, aVal any, bCol string, bVal any) {
	var keep []Row
	for _, r := range db.TableRows(pivot) {
		if valueEq(r[aCol], aVal) && valueEq(r[bCol], bVal) {
			continue
		}
		keep = append(keep, r)
	}
	db.SetTable(pivot, keep)
}
