package app

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"learningwiki/docs"
	"learningwiki/internal/domain"
)

// 写入 Schema 是 Agent 看到的契约。逐项比较可防止新字段通过校验后被 Go 解码静默丢弃。
func TestWriteContract(t *testing.T) {
	type object struct {
		Enum       []string
		Properties map[string]object
		Defs       map[string]object `json:"$defs"`
	}
	readSchema := func(name string) object {
		t.Helper()
		data, err := docs.Schemas.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		var root object
		if err := json.Unmarshal(data, &root); err != nil {
			t.Fatal(err)
		}
		return root
	}
	session := readSchema("upsert-session.schema.json")
	concept := readSchema("upsert-concept.schema.json")
	for _, tc := range []struct {
		name  string
		input any
		spec  object
	}{
		{"session", sessionInput{}, session},
		{"source", domain.Source{}, session.Properties["source"]},
		{"user_expressions", domain.Expression{}, session.Defs["UserExpression"]},
		{"doubts", domain.Doubt{}, session.Defs["DoubtItem"]},
		{"concepts", domain.Link{}, session.Defs["ConceptLink"]},
		{"new_concepts", domain.Concept{}, session.Defs["NewConcept"]},
		{"upsert_concept", domain.Concept{}, concept.Defs["UpsertConceptItem"]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, f := range reflect.VisibleFields(reflect.TypeOf(tc.input)) {
				name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
				// 时间由服务端维护，联合声明不允许修改专题正文。
				if f.Anonymous || name == "created_at" || name == "updated_at" || (tc.name == "new_concepts" && name == "body") {
					continue
				}
				p, ok := tc.spec.Properties[name]
				if !ok || strings.Join(p.Enum, ",") != f.Tag.Get("enum") {
					t.Errorf("字段或枚举不一致 %s (Schema %v, Go %s)", name, p.Enum, f.Tag.Get("enum"))
				}
				delete(tc.spec.Properties, name)
			}
			for name := range tc.spec.Properties {
				t.Errorf("Schema 字段 %s 没有对应的 Go 写入字段", name)
			}
		})
	}
}
