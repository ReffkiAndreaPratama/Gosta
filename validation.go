package gosta

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

// ValidationErrors field->messages.
type ValidationErrors struct {
	Errors map[string][]string `json:"errors"`
}

func (e ValidationErrors) IsEmpty() bool         { return len(e.Errors) == 0 }
func (e ValidationErrors) Has(field string) bool { _, ok := e.Errors[field]; return ok }
func (e ValidationErrors) First(field string) string {
	if v, ok := e.Errors[field]; ok && len(v) > 0 {
		return v[0]
	}
	return ""
}
func (e ValidationErrors) Messages() []string {
	var out []string
	for _, v := range e.Errors {
		out = append(out, v...)
	}
	return out
}

// Validate checks data against `rules`. `rules`: field -> "required|email|min:2".
func Validate(data map[string]string, rules map[string]string) ValidationErrors {
	errs := ValidationErrors{Errors: map[string][]string{}}
	for field, ruleStr := range rules {
		value := data[field]
		_, present := data[field]
		ruleList := strings.Split(ruleStr, "|")
		nullable := containsStr(ruleList, "nullable")
		required := containsStr(ruleList, "required")

		// required
		if required && (!present || strings.TrimSpace(value) == "") {
			errs.add(field, "The "+field+" field is required.")
		}
		empty := !present || strings.TrimSpace(value) == ""
		if empty && !required {
			if nullable {
				continue
			}
			// still run explicit checks only if present; skip rest
			continue
		}

		for _, rule := range ruleList {
			if rule == "required" || rule == "nullable" || rule == "sometimes" {
				continue
			}
			name := rule
			var params []string
			if i := strings.Index(rule, ":"); i >= 0 {
				name = rule[:i]
				params = strings.Split(rule[i+1:], ",")
			}
			checkRule(&errs, field, value, name, params, data, required)
		}
	}
	return errs
}

func (e *ValidationErrors) add(field, msg string) { e.Errors[field] = append(e.Errors[field], msg) }

func checkRule(errs *ValidationErrors, field, value, name string, params []string, data map[string]string, required bool) {
	switch name {
	case "string":
	case "numeric":
		if value != "" {
			if _, err := strconv.ParseFloat(value, 64); err != nil {
				errs.add(field, "The "+field+" field must be a number.")
			}
		}
	case "integer":
		if value != "" {
			if _, err := strconv.ParseInt(value, 10, 64); err != nil {
				errs.add(field, "The "+field+" field must be an integer.")
			}
		}
	case "boolean":
		switch value {
		case "", "0", "1", "true", "false", "on", "off", "yes", "no":
		default:
			errs.add(field, "The "+field+" field must be true or false.")
		}
	case "email":
		if value != "" && !isEmail(value) {
			errs.add(field, "The "+field+" field must be a valid email address.")
		}
	case "url":
		if value != "" && !(strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://")) {
			errs.add(field, "The "+field+" field must be a valid URL.")
		}
	case "alpha":
		if value != "" && !isAlpha(value) {
			errs.add(field, "The "+field+" field must only contain letters.")
		}
	case "alpha_num":
		if value != "" && !isAlphaNum(value) {
			errs.add(field, "The "+field+" field must only contain letters and numbers.")
		}
	case "alpha_dash":
		if value != "" && !isAlphaDash(value) {
			errs.add(field, "The "+field+" field may only contain letters, numbers, dashes and underscores.")
		}
	case "min":
		if len(params) > 0 {
			n, _ := strconv.ParseFloat(params[0], 64)
			if sizeOf(value, containsStr(params, "numeric")) < n && sizeOfStr(value) < int(n) {
				// numeric min vs string min
				if num, err := strconv.ParseFloat(value, 64); err == nil {
					if num < n {
						errs.add(field, "The "+field+" field must be at least "+params[0]+".")
					}
				} else if len(value) < int(n) {
					errs.add(field, "The "+field+" field must be at least "+params[0]+".")
				}
			}
		}
	case "max":
		if len(params) > 0 {
			n, _ := strconv.ParseFloat(params[0], 64)
			if num, err := strconv.ParseFloat(value, 64); err == nil {
				if num > n {
					errs.add(field, "The "+field+" field must not be greater than "+params[0]+".")
				}
			} else if len(value) > int(n) {
				errs.add(field, "The "+field+" field must not be greater than "+params[0]+".")
			}
		}
	case "between":
		if len(params) >= 2 {
			lo, _ := strconv.ParseFloat(params[0], 64)
			hi, _ := strconv.ParseFloat(params[1], 64)
			num, _ := strconv.ParseFloat(value, 64)
			if num < lo || num > hi {
				errs.add(field, "The "+field+" field must be between "+params[0]+" and "+params[1]+".")
			}
		}
	case "in":
		if !containsStr(params, value) {
			errs.add(field, "The selected "+field+" is invalid.")
		}
	case "not_in":
		if containsStr(params, value) {
			errs.add(field, "The selected "+field+" is invalid.")
		}
	case "confirmed":
		if value != data[field+"_confirmation"] {
			errs.add(field, "The "+field+" confirmation does not match.")
		}
	case "same":
		if len(params) > 0 && value != data[params[0]] {
			errs.add(field, "The "+field+" field must match "+params[0]+".")
		}
	case "different":
		if len(params) > 0 && value == data[params[0]] {
			errs.add(field, "The "+field+" field must be different from "+params[0]+".")
		}
	case "date":
		if value != "" && !isDate(value) {
			errs.add(field, "The "+field+" field must be a valid date.")
		}
	case "json":
		if value != "" && !isJSON(value) {
			errs.add(field, "The "+field+" field must be a valid JSON string.")
		}
	case "starts_with":
		if value != "" && !hasAnyPrefix(value, params) {
			errs.add(field, "The "+field+" field must start with one of the given values.")
		}
	case "ends_with":
		if value != "" && !hasAnySuffix(value, params) {
			errs.add(field, "The "+field+" field must end with one of the given values.")
		}
	case "regex":
		if len(params) > 0 && value != "" {
			if ok, _ := regexp.MatchString(params[0], value); !ok {
				errs.add(field, "The "+field+" field format is invalid.")
			}
		}
	case "uuid":
		if value != "" && !isUUID(value) {
			errs.add(field, "The "+field+" field must be a valid UUID.")
		}
	case "required_if":
		if len(params) >= 2 && data[params[0]] == params[1] && strings.TrimSpace(value) == "" {
			errs.add(field, "The "+field+" field is required when "+params[0]+" is "+params[1]+".")
		}
	}
}

func containsStr(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func sizeOf(value string, numeric bool) float64 {
	if numeric {
		f, _ := strconv.ParseFloat(value, 64)
		return f
	}
	return float64(len(value))
}
func sizeOfStr(s string) int { return len(s) }

func isEmail(s string) bool {
	at := strings.Index(s, "@")
	if at <= 0 {
		return false
	}
	local, domain := s[:at], s[at+1:]
	return local != "" && strings.Contains(domain, ".") && !strings.HasPrefix(domain, ".") && !strings.HasSuffix(domain, ".") && !strings.Contains(s, " ")
}
func isAlpha(s string) bool {
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			return false
		}
	}
	return true
}
func isAlphaNum(s string) bool {
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}
func isAlphaDash(s string) bool {
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}
func isDate(s string) bool {
	re := regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	return re.MatchString(s)
}
func isJSON(s string) bool { return json.Valid([]byte(s)) }
func isUUID(s string) bool {
	clean := strings.ReplaceAll(s, "-", "")
	if len(clean) != 32 {
		return false
	}
	for _, c := range clean {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}
func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}
func hasAnySuffix(s string, suffixes []string) bool {
	for _, p := range suffixes {
		if strings.HasSuffix(s, p) {
			return true
		}
	}
	return false
}

// ValidateDB is Validate + `unique`/`exists` rules against the DB.
// `unique:table,column[,ignore_id]`, `exists:table,column`.
func ValidateDB(db *Database, data map[string]string, rules map[string]string) ValidationErrors {
	errs := Validate(data, rules)
	for field, ruleStr := range rules {
		value := data[field]
		if strings.TrimSpace(value) == "" {
			continue
		}
		for _, rule := range strings.Split(ruleStr, "|") {
			name := rule
			var params []string
			if i := strings.Index(rule, ":"); i >= 0 {
				name = rule[:i]
				params = strings.Split(rule[i+1:], ",")
			}
			switch name {
			case "unique":
				if len(params) >= 2 {
					table, column := params[0], params[1]
					ignoreID := ""
					if len(params) >= 3 {
						ignoreID = params[2]
					}
					if !ValidateUnique(db, table, column, value, ignoreID) {
						errs.add(field, "The "+field+" has already been taken.")
					}
				}
			case "exists":
				if len(params) >= 2 {
					if !ValidateExists(db, params[0], params[1], value) {
						errs.add(field, "The selected "+field+" is invalid.")
					}
				}
			}
		}
	}
	return errs
}

// ValidateUnique checks no row has column==value (except ignoreID).
func ValidateUnique(db *Database, table, column, value, ignoreID string) bool {
	for _, r := range db.TableRows(table) {
		if valueEq(r[column], value) {
			if ignoreID != "" && valueEq(r["id"], ignoreID) {
				continue
			}
			return false
		}
	}
	return true
}

// ValidateExists checks a row exists with column==value.
func ValidateExists(db *Database, table, column, value string) bool {
	for _, r := range db.TableRows(table) {
		if valueEq(r[column], value) {
			return true
		}
	}
	return false
}
