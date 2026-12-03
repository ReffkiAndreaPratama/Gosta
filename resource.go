package gosta

// JsonResource transforms a value into output.
type JsonResource interface{ ToJSON() any }

// ToResponse wraps a resource in `data`.
func ToResponse(r JsonResource) any { return map[string]any{"data": r.ToJSON()} }

// ResourceCollection.
type ResourceCollection struct {
	Items []JsonResource
	Meta  any
}

func NewResourceCollection(items []JsonResource) *ResourceCollection {
	return &ResourceCollection{Items: items}
}

func (c *ResourceCollection) WithMeta(meta any) *ResourceCollection { c.Meta = meta; return c }

func (c *ResourceCollection) ToJSON() any {
	data := []any{}
	for _, i := range c.Items {
		data = append(data, i.ToJSON())
	}
	if c.Meta != nil {
		return map[string]any{"data": data, "meta": c.Meta}
	}
	return map[string]any{"data": data}
}

// AnonymousResource wraps raw data.
type AnonymousResource struct{ Value any }

func (a AnonymousResource) ToJSON() any { return a.Value }

// DataResponse wraps raw JSON in `data`.
func DataResponse(v any) any { return map[string]any{"data": v} }
