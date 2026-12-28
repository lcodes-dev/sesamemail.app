package actions

import (
	"context"
	"slices"

	"go.laravel.com/db"
	"uuid"

	"app/models"
)

// Variable is something about each person that an email can say.
type Variable struct {
	Name string `json:"name"`
	// Label is how the contact's attribute was written, or "" for the built-in ones.
	Label string `json:"label"`
	// Sample is somebody's value.
	Sample string `json:"sample"`
	// Missing counts the people who have none.
	Missing int64 `json:"missing"`
}

type Variables struct {
	People    int64      `json:"people"`
	Variables []Variable `json:"variables"`
}

// VariablesOf lists what emails to the list can say, or to anybody in the workspace without one.
func VariablesOf(ctx context.Context, workspaceID uuid.UUID, listID *uuid.UUID) (Variables, error) {
	reached, args := "contacts.workspace_id = ?", []any{workspaceID}
	if listID != nil {
		reached += " and exists (select 1 from list_members where contact_id = contacts.id and list_id = ? and status = ?)"
		args = append(args, *listID, models.MemberSubscribed)
	}
	type totals struct {
		People int64
		Named  int64
		Name   *string
		Email  *string
	}
	total, err := db.SelectOne[totals](ctx, `
		select count(*) as people, count(*) filter (where trim(name) <> '') as named,
		       (array_agg(trim(name) order by created_at desc) filter (where trim(name) <> ''))[1] as name,
		       (array_agg(email order by created_at desc))[1] as email
		from contacts where `+reached, args...)
	if err != nil {
		return Variables{}, err
	}
	type attribute struct {
		Key    string
		Had    int64
		Sample string
	}
	attributes, err := db.Select[attribute](ctx, `
		select key, count(*) as had, max(left(value, 60)) as sample
		from contacts cross join jsonb_each_text(attributes) as attribute(key, value)
		where value <> '' and jsonb_typeof(attributes -> key) not in ('object', 'array') and `+reached+`
		group by key order by key limit 200`, args...)
	if err != nil {
		return Variables{}, err
	}

	sample := ContactVars("ana@example.com", new("Ana Lima"), nil, "", "")
	if total.Email != nil {
		sample = ContactVars(*total.Email, total.Name, nil, "", "")
	}
	found := Variables{People: total.People, Variables: []Variable{}}
	for _, name := range []string{"first_name", "name", "email"} {
		variable := Variable{Name: name}
		variable.Sample, _ = sample[name].(string)
		if name != "email" {
			variable.Missing = total.People - total.Named
		}
		found.Variables = append(found.Variables, variable)
	}
	for _, attribute := range attributes {
		name := variableName(attribute.Key)
		if slices.ContainsFunc(found.Variables, func(other Variable) bool { return other.Name == name }) || slices.Contains(BuiltIn, name) {
			continue
		}
		found.Variables = append(found.Variables, Variable{
			Name: name, Label: attribute.Key, Sample: attribute.Sample, Missing: total.People - attribute.Had,
		})
	}

	return found, nil
}
