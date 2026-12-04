//go:build !unix

package grokdesk

func lockBanFile() func() { return func() {} }
