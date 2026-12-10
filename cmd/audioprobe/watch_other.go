//go:build !darwin

package main

func startWatch()           {}
func watchMark(what string) {}

var tapEnabled bool

func tapBegin() {}
func tapEnd()   {}
