package delivery

import (
	"fmt"
	"ofam.dev/o-md/subsystems/values"
)

var instances values.Named[*Delivery]

func Register(name string, instance *Delivery) { instances.Register(name, instance) }
func Get(name string) (*Delivery, bool)        { return instances.Get(name) }
func Remove(name string) bool                  { return instances.Remove(name) }
func Keys() []string                           { return instances.Keys() }
func Send(plan Plan) (int, error)              { return defaultSend(plan) }
func defaultSend(plan Plan) (int, error) {
	instance, ok := Get("default")
	if !ok {
		return 0, fmt.Errorf("delivery default is not registered")
	}
	return instance.Send(plan)
}
