package event

import (
	"context"
	"errors"
	"regexp"
)

type Handler func(context.Context, Event) error

type Options struct {
	Filter   Filter
	Consumer string
	After    *Cursor
	Attempts int
}

var consumer = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)

func (o Options) Validate() error {
	if err := o.Filter.Validate(); err != nil {
		return err
	}
	if o.Consumer != "" && !consumer.MatchString(o.Consumer) {
		return errors.New("invalid consumer name")
	}
	if o.After != nil && *o.After < 0 {
		return errors.New("negative event cursor")
	}
	if o.Attempts < 0 || o.Attempts > 100 {
		return errors.New("attempts must be 1 through 100 or zero for defaults")
	}
	return nil
}
