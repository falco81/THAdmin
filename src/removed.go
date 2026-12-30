package main

import (
	"context"
	"net/http"
)

// What THAdmin has for NewGRFs, scripts and scenarios has no counterpart in
// OpenTH, whose players cannot load content from a server. The places that ask
// for it get the answer of a server without any.

type mods struct{ srv *server }

func (mods) changing(http.ResponseWriter) bool { return false }
func (mods) prepareNew(context.Context) error  { return nil }

func modFail(w http.ResponseWriter, err error) { oops(w, err) }
