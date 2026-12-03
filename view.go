package gosta

import (
	"encoding/json"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Scope is template data.
type Scope = map[string]any

// View renders a template.
type View struct {
	Name string
	Data Scope
}

// NewView / View make.
func NewView(name string, data Scope) View { return View{Name: name, Data: data} }

// Render renders the named template from the views directory.
func (v View) Render(viewsDir string) string { return RenderView(viewsDir, v.Name, v.Data) }

var viewsDir = "resources/views"

// SetViewsDir sets the views directory.
func SetViewsDir(d string) { viewsDir = d }

// ViewFn `view(name, data)` returns rendered string using configured dir.
func ViewFn(name string, data Scope) string { return RenderView(viewsDir, name, data) }

// RenderView renders a named template.
func RenderView(root, name string, data Scope) string {
	name = strings.ReplaceAll(name, ".", "/")
	candidates := []string{
		filepath.Join(root, name+".html"),
		filepath.Join(root, name+".blade.html"),
		filepath.Join(root, name+".gosta.html"),
		filepath.Join(root, name),
	}
	for _, c := range candidates {
		if b, err := os.ReadFile(c); err == nil {
			return RenderString(string(b), data, root)
		}
	}
	return "<!-- view not found: " + name + " -->"
}

// RenderString renders a template string.
func RenderString(tpl string, data Scope, root string) string {
	// strip comments
	tpl = reBladeComment.ReplaceAllString(tpl, "")
	// verbatim
	var verbatims []string
	tpl = reVerbatim.ReplaceAllStringFunc(tpl, func(m string) string {
		inner := reVerbatim.FindStringSubmatch(m)[1]
		idx := len(verbatims)
		verbatims = append(verbatims, inner)
		return "\x00V" + strconv.Itoa(idx) + "\x00"
	})

	// @extends + @section
	out := renderSections(tpl, data, root)

	// restore verbatim
	for i, v := range verbatims {
		out = strings.ReplaceAll(out, "\x00V"+strconv.Itoa(i)+"\x00", v)
	}
	return out
}

var reBladeComment = regexp.MustCompile(`(?s)\{\{--.*?--\}\}`)
var reVerbatim = regexp.MustCompile(`(?s)@verbatim(.*?)@endverbatim`)

func renderSections(tpl string, data Scope, root string) string {
	layout := ""
	// @extends("layout")
	if re := regexp.MustCompile(`@extends\(\s*["']([^"']+)["']\s*\)`); re.MatchString(tpl) {
		layout = re.FindStringSubmatch(tpl)[1]
		tpl = re.ReplaceAllString(tpl, "")
	}

	sections := map[string]string{}
	// block @section("name")...@endsection
	secRe := regexp.MustCompile(`(?s)@section\(\s*["']([^"']+)["']\s*\)(.*?)@endsection`)
	tpl = secRe.ReplaceAllStringFunc(tpl, func(m string) string {
		sm := secRe.FindStringSubmatch(m)
		sections[sm[1]] = renderInner(sm[2], data, root)
		return ""
	})
	// inline @section("name","value")
	inlineRe := regexp.MustCompile(`@section\(\s*["']([^"']+)["']\s*,\s*["']([^"']*)["']\s*\)`)
	tpl = inlineRe.ReplaceAllStringFunc(tpl, func(m string) string {
		sm := inlineRe.FindStringSubmatch(m)
		sections[sm[1]] = sm[2]
		return ""
	})

	body := renderInner(tpl, data, root)

	if layout != "" {
		name := strings.ReplaceAll(layout, ".", "/")
		var layoutTpl string
		for _, c := range []string{filepath.Join(root, name+".html"), filepath.Join(root, name+".blade.html"), filepath.Join(root, name)} {
			if b, err := os.ReadFile(c); err == nil {
				layoutTpl = string(b)
				break
			}
		}
		if layoutTpl != "" {
			layoutTpl = reBladeComment.ReplaceAllString(layoutTpl, "")
			sections["__body__"] = body
			return renderLayout(layoutTpl, sections, data, root)
		}
	}
	return body
}

func renderLayout(layout string, sections map[string]string, data Scope, root string) string {
	// @yield("name", default)
	yieldRe := regexp.MustCompile(`@yield\(\s*["']([^"']+)["'](?:\s*,\s*["']([^"']*)["'])?\s*\)`)
	layout = yieldRe.ReplaceAllStringFunc(layout, func(m string) string {
		sm := yieldRe.FindStringSubmatch(m)
		name := sm[1]
		def := ""
		if len(sm) > 2 {
			def = sm[2]
		}
		if c, ok := sections[name]; ok {
			return c
		}
		// default yield('content') -> body
		if name == "content" {
			if c, ok := sections["content"]; ok {
				return c
			}
		}
		return def
	})
	return renderInner(layout, data, root)
}

func renderInner(tpl string, data Scope, root string) string {
	// control structures via simple scanning
	tpl = renderFor(tpl, data, root)
	tpl = renderForeach(tpl, data, root)
	tpl = renderIf(tpl, data, root)
	tpl = renderUnless(tpl, data, root)
	// @isset/@empty simplified
	issetRe := regexp.MustCompile(`(?s)@isset\(([^)]+)\)(.*?)@endisset`)
	tpl = issetRe.ReplaceAllStringFunc(tpl, func(m string) string {
		sm := issetRe.FindStringSubmatch(m)
		if !evalExpr(sm[1], data).nilVal() {
			return renderInner(sm[2], data, root)
		}
		return ""
	})
	emptyRe := regexp.MustCompile(`(?s)@empty\(([^)]+)\)(.*?)@endempty`)
	tpl = emptyRe.ReplaceAllStringFunc(tpl, func(m string) string {
		sm := emptyRe.FindStringSubmatch(m)
		if !evalExpr(sm[1], data).truthy() {
			return renderInner(sm[2], data, root)
		}
		return ""
	})
	// @while(cond)...@endwhile (single pass; no mutation)
	whileRe := regexp.MustCompile(`(?s)@while\(([^)]+)\)(.*?)@endwhile`)
	tpl = whileRe.ReplaceAllStringFunc(tpl, func(m string) string {
		sm := whileRe.FindStringSubmatch(m)
		if evalCond(sm[1], data) {
			return renderInner(sm[2], data, root)
		}
		return ""
	})
	// @include
	incRe := regexp.MustCompile(`@include\(\s*["']([^"']+)["']\s*\)`)
	tpl = incRe.ReplaceAllStringFunc(tpl, func(m string) string {
		name := incRe.FindStringSubmatch(m)[1]
		return RenderView(root, name, data)
	})
	// @csrf
	tpl = strings.ReplaceAll(tpl, "@csrf", `<input type="hidden" name="_token" value="`+html.EscapeString(toStr(data["_token"]))+`">`)
	// @json(expr)
	jsonRe := regexp.MustCompile(`@json\(([^)]+)\)`)
	tpl = jsonRe.ReplaceAllStringFunc(tpl, func(m string) string {
		return jsonString(evalExpr(jsonRe.FindStringSubmatch(m)[1], data).v)
	})
	// interpolations
	return renderInterpolations(tpl, data)
}

func renderInterpolations(s string, data Scope) string {
	// raw {!! !!}
	rawRe := regexp.MustCompile(`\{!!\s*(.+?)\s*!!\}`)
	s = rawRe.ReplaceAllStringFunc(s, func(m string) string {
		return valueToString(evalExpr(rawRe.FindStringSubmatch(m)[1], data).v)
	})
	// escaped {{ }}
	escRe := regexp.MustCompile(`\{\{\s*(.+?)\s*\}\}`)
	s = escRe.ReplaceAllStringFunc(s, func(m string) string {
		return html.EscapeString(valueToString(evalExpr(escRe.FindStringSubmatch(m)[1], data).v))
	})
	return s
}

func renderForeach(tpl string, data Scope, root string) string {
	re := regexp.MustCompile(`(?s)@foreach\(([^)]+)\)(.*?)@endforeach`)
	for re.MatchString(tpl) {
		tpl = re.ReplaceAllStringFunc(tpl, func(m string) string {
			sm := re.FindStringSubmatch(m)
			args := sm[1]
			body := sm[2]
			// `items as item` / `items as key => value`
			asIdx := strings.Index(args, " as ")
			if asIdx < 0 {
				return ""
			}
			expr := strings.TrimSpace(args[:asIdx])
			binding := strings.TrimSpace(args[asIdx+4:])
			items := evalExpr(expr, data).arrVal()
			keyName, valName := "__key", binding
			if kv := strings.SplitN(binding, "=>", 2); len(kv) == 2 {
				keyName = strings.TrimSpace(kv[0])
				valName = strings.TrimSpace(kv[1])
			}
			var sb strings.Builder
			n := len(items)
			for i, item := range items {
				scope := cloneScope(data)
				scope[valName] = item
				scope[keyName] = i
				scope["loop"] = map[string]any{"index": i + 1, "iteration": i + 1, "first": i == 0, "last": i+1 == n, "count": n}
				sb.WriteString(renderInner(body, scope, root))
			}
			return sb.String()
		})
	}
	return tpl
}

func renderIf(tpl string, data Scope, root string) string {
	// simple non-nested @if...@else...@endif
	re := regexp.MustCompile(`(?s)@if\(([^)]+)\)(.*?)(?:@else(.*?))?@endif`)
	for re.MatchString(tpl) {
		tpl = re.ReplaceAllStringFunc(tpl, func(m string) string {
			sm := re.FindStringSubmatch(m)
			cond := evalCond(sm[1], data)
			thenBranch := sm[2]
			elseBranch := ""
			if len(sm) > 3 {
				elseBranch = sm[3]
			}
			if cond {
				return renderInner(thenBranch, data, root)
			}
			return renderInner(elseBranch, data, root)
		})
	}
	return tpl
}

func renderUnless(tpl string, data Scope, root string) string {
	re := regexp.MustCompile(`(?s)@unless\(([^)]+)\)(.*?)@endunless`)
	for re.MatchString(tpl) {
		tpl = re.ReplaceAllStringFunc(tpl, func(m string) string {
			sm := re.FindStringSubmatch(m)
			if !evalCond(sm[1], data) {
				return renderInner(sm[2], data, root)
			}
			return ""
		})
	}
	return tpl
}

func cloneScope(s Scope) Scope {
	out := Scope{}
	for k, v := range s {
		out[k] = v
	}
	return out
}

func evalCond(expr string, scope Scope) bool { return evalExpr(expr, scope).truthy() }

// bladeValue wraps a value for template logic.
type bladeValue struct{ v any }

func evalExpr(expr string, scope Scope) bladeValue {
	expr = strings.TrimSpace(expr)
	// `??` null coalescing
	if parts := strings.SplitN(expr, "??", 2); len(parts) == 2 {
		left := evalExpr(parts[0], scope)
		if left.nilVal() {
			return evalExpr(parts[1], scope)
		}
		return left
	}
	// comparisons
	for _, op := range []string{"==", "!=", ">=", "<=", ">", "<"} {
		if idx := strings.Index(expr, op); idx >= 0 {
			l := evalExpr(expr[:idx], scope)
			r := evalExpr(expr[idx+len(op):], scope)
			res := compareBlade(l, r, op)
			return bladeValue{v: res}
		}
	}
	// boolean
	if strings.HasPrefix(expr, "!") {
		return bladeValue{v: !evalExpr(strings.TrimPrefix(expr, "!"), scope).truthy()}
	}
	// literals
	if expr == "true" {
		return bladeValue{v: true}
	}
	if expr == "false" {
		return bladeValue{v: false}
	}
	if expr == "null" || expr == "nil" {
		return bladeValue{v: nil}
	}
	if len(expr) >= 2 && (expr[0] == '"' && expr[len(expr)-1] == '"' || expr[0] == '\'' && expr[len(expr)-1] == '\'') {
		return bladeValue{v: expr[1 : len(expr)-1]}
	}
	if n, err := strconv.ParseFloat(expr, 64); err == nil {
		return bladeValue{v: n}
	}
	// dot access
	return bladeValue{v: lookupPath(expr, scope)}
}

func compareBlade(l, r bladeValue, op string) bool {
	switch op {
	case "==":
		return valueToString(l.v) == valueToString(r.v) || numEq(l.v, r.v)
	case "!=":
		return !(valueToString(l.v) == valueToString(r.v) || numEq(l.v, r.v))
	case ">":
		return numOf(l.v) > numOf(r.v)
	case "<":
		return numOf(l.v) < numOf(r.v)
	case ">=":
		return numOf(l.v) >= numOf(r.v)
	case "<=":
		return numOf(l.v) <= numOf(r.v)
	}
	return false
}

func numEq(a, b any) bool {
	_, oka := toFloat(a)
	_, okb := toFloat(b)
	return oka && okb && numOf(a) == numOf(b)
}
func numOf(v any) float64 { f, _ := toFloat(v); return f }

func lookupPath(expr string, scope Scope) any {
	parts := strings.Split(expr, ".")
	var cur any = scope
	for _, p := range parts {
		p = strings.TrimSpace(p)
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m[p]
	}
	return cur
}

func (b bladeValue) truthy() bool {
	switch t := b.v.(type) {
	case nil:
		return false
	case bool:
		return t
	case string:
		return t != "" && t != "0"
	case int:
		return t != 0
	case float64:
		return t != 0
	case []any:
		return len(t) > 0
	case map[string]any:
		return len(t) > 0
	}
	return true
}

func (b bladeValue) nilVal() bool { return b.v == nil }
func (b bladeValue) arrVal() []any {
	if a, ok := b.v.([]any); ok {
		return a
	}
	return nil
}

func valueToString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		return strconv.FormatBool(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return jsonString(v)
	}
}

func jsonString(v any) string { b, _ := json.Marshal(v); return string(b) }

// Escape HTML.
func EscapeHTML(s string) string { return html.EscapeString(s) }

func renderFor(tpl string, data Scope, root string) string {
	re := regexp.MustCompile(`(?s)@for\(([^)]+)\)(.*?)@endfor`)
	for re.MatchString(tpl) {
		tpl = re.ReplaceAllStringFunc(tpl, func(m string) string {
			sm := re.FindStringSubmatch(m)
			args := sm[1]
			body := sm[2]
			parts := strings.Split(args, ";")
			if len(parts) < 3 {
				return ""
			}
			init := strings.TrimSpace(parts[0])
			cond := strings.TrimSpace(parts[1])
			inc := strings.TrimSpace(parts[2])
			// parse init `name = value`
			var name string
			var start int
			if i := strings.Index(init, "="); i >= 0 {
				name = strings.TrimSpace(init[:i])
				start, _ = strconv.Atoi(strings.TrimSpace(init[i+1:]))
			} else {
				return ""
			}
			var sb strings.Builder
			cur := start
			guard := 0
			for {
				scope := cloneScope(data)
				scope[name] = cur
				if !evalCond(cond, scope) {
					break
				}
				sb.WriteString(renderInner(body, scope, root))
				cur = applyIncrement(cur, inc, name)
				guard++
				if guard > 100000 {
					break
				}
			}
			return sb.String()
		})
	}
	return tpl
}

func applyIncrement(cur int, inc, name string) int {
	if inc == name+"++" {
		return cur + 1
	}
	if inc == name+"--" {
		return cur - 1
	}
	if strings.HasPrefix(inc, name+"+=") {
		n, _ := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(inc, name+"+=")))
		return cur + n
	}
	if strings.HasPrefix(inc, name+"-=") {
		n, _ := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(inc, name+"-=")))
		return cur - n
	}
	return cur + 1
}
