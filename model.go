package gosta

import "time"

// Model is an Eloquent-style model.
type Model interface {
	TableName() string
	PrimaryKey() string
	GetID() string
	SetID(string)
}

// SoftDeletes is implemented by models using soft deletes.
type SoftDeletes interface {
	SoftDeletes() bool
}

// BaseModel can be embedded to satisfy Model boilerplate.
type BaseModel struct {
	ID        any    `json:"id,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
	DeletedAt string `json:"deleted_at,omitempty"`
}

func (b *BaseModel) PrimaryKey() string { return "id" }
func (b *BaseModel) GetID() string      { return toStr(b.ID) }
func (b *BaseModel) SetID(id string) {
	if n, ok := toInt(id); ok {
		b.ID = n
	} else {
		b.ID = id
	}
}

func timestamp() string { return time.Now().Format("2006-01-02 15:04:05") }

// CreateModel inserts a model. Returns assigned id.
func CreateModel(m Model) any {
	row := EncodeRow(m)
	table := m.TableName()
	if row["created_at"] == nil {
		row["created_at"] = timestamp()
	}
	row["updated_at"] = timestamp()
	id := DB().Insert(table, row)
	m.SetID(toStr(id))
	return id
}

// SaveModel inserts or updates.
func SaveModel(m Model) {
	row := EncodeRow(m)
	table := m.TableName()
	pk := m.PrimaryKey()
	// drop empty pk
	if v, ok := row[pk]; !ok || v == nil || v == "" || v == float64(0) {
		delete(row, pk)
	}
	row["updated_at"] = timestamp()
	if m.GetID() != "" {
		var idVal any = m.GetID()
		if n, ok := toInt(m.GetID()); ok {
			idVal = n
		}
		DB().UpdateWhere(table, pk, idVal, row)
		return
	}
	id := DB().Insert(table, row)
	m.SetID(toStr(id))
}

// FindModel finds a model by id into out. Returns true if found.
func FindModel(table, pk string, id any, out any) bool {
	row, ok := DB().Table(table).Where(pk, id).First()
	if !ok {
		return false
	}
	_ = Decode(row, out)
	return true
}

// Find is a generic find by `id`.
func Find[T any](table string, id any) (T, bool) {
	var out T
	row, ok := DB().Table(table).Where("id", id).First()
	if !ok {
		return out, false
	}
	_ = Decode(row, &out)
	return out, true
}

// All returns all rows decoded.
func All[T any](table string) []T {
	rows := DB().Table(table).Get()
	out := make([]T, 0, len(rows))
	for _, r := range rows {
		var v T
		if Decode(r, &v) == nil {
			out = append(out, v)
		}
	}
	return out
}

// DeleteModel deletes. Soft delete if model implements SoftDeletes + true.
func DeleteModel(m Model) bool {
	table := m.TableName()
	pk := m.PrimaryKey()
	id := m.GetID()
	if id == "" {
		return false
	}
	var idVal any = id
	if n, ok := toInt(id); ok {
		idVal = n
	}
	if sd, ok := m.(SoftDeletes); ok && sd.SoftDeletes() {
		return DB().UpdateWhere(table, pk, idVal, Row{"deleted_at": timestamp()}) > 0
	}
	return DB().DeleteWhere(table, pk, idVal) > 0
}

// ForceDeleteModel permanently deletes.
func ForceDeleteModel(m Model) bool {
	id := m.GetID()
	if id == "" {
		return false
	}
	var idVal any = id
	if n, ok := toInt(id); ok {
		idVal = n
	}
	return DB().DeleteWhere(m.TableName(), m.PrimaryKey(), idVal) > 0
}

// RestoreModel restores a soft-deleted model.
func RestoreModel(m Model) bool {
	id := m.GetID()
	if id == "" {
		return false
	}
	var idVal any = id
	if n, ok := toInt(id); ok {
		idVal = n
	}
	return DB().UpdateWhere(m.TableName(), m.PrimaryKey(), idVal, Row{"deleted_at": nil}) > 0
}
