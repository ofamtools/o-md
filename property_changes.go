package main

import (
	"fmt"
	"ofam.dev/o-md/subsystems/values"
	"reflect"
	"time"
)

type propertyEffect struct {
	Operation string `json:"operation"`
	Source    string `json:"source"`
	Target    string `json:"target"`
}

func applyRecordProperties(store *Store, ref string, patch map[string]any) (docRow, error) {
	current, err := store.Properties(ref)
	if err != nil {
		return docRow{}, err
	}
	effects, err := propertyEffects(current, patch)
	if err != nil {
		return docRow{}, err
	}
	return store.ApplyPropertyChanges(ref, patch, effects)
}
func propertyEffects(current, patch map[string]any) ([]values.Effect, error) {
	var effects []values.Effect
	for property, rule := range catalogValue[map[string]propertyEffect]("property-effects") {
		next, changed := patch[property]
		if !changed || reflect.DeepEqual(next, current[property]) {
			continue
		}
		effect := values.Effect{Operation: rule.Operation, From: fmt.Sprint(current[rule.Source]), To: fmt.Sprint(next)}
		if rule.Target != "" {
			effect.To = fmt.Sprint(current[rule.Target])
		}
		if rule.Operation == "timestamp" {
			modified, err := time.Parse(time.RFC3339Nano, fmt.Sprint(next))
			if err != nil {
				return nil, err
			}
			effect.Modified = modified
		}
		effects = append(effects, effect)
	}
	return effects, nil
}
