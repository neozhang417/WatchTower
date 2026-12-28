package mysql

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

var tokenRE = regexp.MustCompile(`^(?:"(?:[^"\\]|\\.)*"|[\pL_][\pL_0-9.\[\]]*|-?[0-9]+(?:\.[0-9]+)?|>=|<=|!=|[=<>~(),])`)
var payloadField = regexp.MustCompile(`^payload(\.[\pL_][\pL_0-9]*(\[[0-9]+\])*)+$`)
var numericLiteral = regexp.MustCompile("^[-]?[0-9]+([.][0-9]+)?$")
var badExpr = errors.New("invalid filter")

type parser struct {
	tokens []string
	args   []any
	bad    bool
}

// Expression emits only fixed syntax and allowlisted fields/operators.
// All literals and JSON paths travel separately as bound parameters.
func Expression(raw string) (string, []any, error) {
	var p parser
	if len(raw) > 2048 {
		return "", nil, badExpr
	}
	for raw = strings.TrimSpace(raw); raw != ""; raw = strings.TrimSpace(raw) {
		t := tokenRE.FindString(raw)
		if t == "" || len(p.tokens) >= 128 {
			return "", nil, badExpr
		}
		raw = raw[len(t):]
		p.tokens = append(p.tokens, t)
	}
	sql := p.or()
	if p.bad || len(p.tokens) != 0 {
		return "", nil, badExpr
	}
	return sql, p.args, nil
}
func (p *parser) take() string {
	if len(p.tokens) == 0 {
		p.bad = true
		return ""
	}
	t := p.tokens[0]
	p.tokens = p.tokens[1:]
	return t
}
func (p *parser) eat(t string) bool {
	if len(p.tokens) > 0 && strings.EqualFold(t, p.tokens[0]) {
		p.take()
		return true
	}
	return false
}
func (p *parser) or() string {
	s := p.and()
	for p.eat("OR") {
		s += " OR " + p.and()
	}
	return s
}
func (p *parser) and() string {
	s := p.term()
	for p.eat("AND") {
		s += " AND " + p.term()
	}
	return s
}
func (p *parser) value() string {
	v := p.take()
	if strings.HasPrefix(v, "\"") {
		x, err := strconv.Unquote(v)
		if err != nil {
			p.bad = true
		}
		return x
	}
	if strings.ContainsAny(v, "(),~=<>!") {
		p.bad = true
	}
	return v
}
func (p *parser) term() string {
	if p.eat("NOT") {
		return "NOT (" + p.term() + ")"
	}
	if p.eat("(") {
		s := p.or()
		if !p.eat(")") {
			p.bad = true
		}
		return "(" + s + ")"
	}
	col := p.take()
	switch col {
	case "user_id":
		col = "user"
	case "duration":
		col = "value"
	case "level", "message", "agent", "func", "user", "trace", "span", "parent", "service", "name", "task", "resource", "code", "value":
	default:
		if !payloadField.MatchString(col) {
			p.bad = true
			return ""
		}
		p.args = append(p.args, "$.Payload"+col[7:])
		col = "JSON_UNQUOTE(JSON_EXTRACT(extra,?))"
	}
	op := strings.ToUpper(p.take())
	if op == "IN" {
		if !p.eat("(") {
			p.bad = true
			return ""
		}
		marks := []string{"?"}
		p.args = append(p.args, p.value())
		for p.eat(",") {
			marks = append(marks, "?")
			p.args = append(p.args, p.value())
		}
		if !p.eat(")") {
			p.bad = true
		}
		return col + " IN (" + strings.Join(marks, ",") + ")"
	}
	v := p.value()
	switch op {
	case "=", "!=":
	case "<", ">", "<=", ">=":
		n, err := strconv.ParseFloat(v, 64)
		if err != nil || !numericLiteral.MatchString(v) {
			p.bad = true
		}
		p.args = append(p.args, n)
		return "JSON_VALUE(JSON_OBJECT('n'," + col + "),'$.n' RETURNING DOUBLE NULL ON ERROR) " + op + " ?"
	case "~":
		if _, err := regexp.Compile(v); err != nil || len(v) > 128 {
			p.bad = true
		}
		op = "REGEXP"
	default:
		p.bad = true
	}
	p.args = append(p.args, v)
	return col + " " + op + " ?"
}
